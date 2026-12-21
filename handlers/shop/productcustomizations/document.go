package productcustomizations

import (
	protocol "app/internal/configprotocol"
	"app/support/cart"
	"app/support/catalog"
	"app/support/documents"
	"app/support/fiscal"
	"app/support/shoplocale"
	"errors"
	"go.laravel.com/db"
	"go.laravel.com/web"
	"strconv"
)

type documentRequest struct {
	Revision   string             `json:"revision"`
	Currency   string             `json:"currency"`
	TotalGross string             `json:"total_gross"`
	Prints     []cart.PrintChoice `json:"prints"`
}

func configuredDocument(r *web.Request, input quoteInput, id int64, variants []protocol.Variant, credits map[cart.ItemKey]int) *web.Response {
	request := input.Document
	if len(request.Prints) > cart.ItemLimit {
		return web.Abort(422)
	}
	items := make([]cart.Item, 0, len(variants))
	terms := cart.QuoteTerms{StockCredits: credits, Prices: map[cart.ConfiguredKey]cart.LinePrice{}}
	for _, v := range variants {
		item := cart.Item{ProductID: id, VariantID: v.ID, Quantity: v.Quantity, ConfigurationID: "preview", PrintChoices: new(db.NewJSON(request.Prints))}
		items = append(items, item)
		terms.Prices[item.ConfiguredKey()] = cart.LinePrice{UnitCents: v.UnitCents, OriginalUnitCents: v.UnitCents}
	}
	plan, err := cart.PreparePrints(r, items)
	if err != nil {
		return web.Fail(err)
	}
	terms.PrintPlan = plan
	return download(r, input.Country, request.Currency, request.TotalGross, items, terms)
}

// Document quotes a single SKU without adding anything to the cart.
func Document(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		VariantID int64  `json:"variant_id"`
		Quantity  int    `json:"quantity"`
		Country   string `json:"country"`
		UnitGross string `json:"unit_gross"`
		Currency  string `json:"currency"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Quantity < 1 || input.Quantity > catalog.MaxQuantity || input.VariantID < 0 || input.Country != "" && !fiscal.ValidCountry(input.Country) {
		return web.Abort(422)
	}
	id, err := catalog.PublicProducts.WhereEq("slug", r.PathValue("slug")).Value[int64](r, "id")
	if err != nil {
		return web.Fail(err)
	}
	offer, err := cart.Lookup(r, id, input.VariantID)
	if errors.Is(err, cart.ErrUnavailable) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	tariff, err := fiscal.Resolve(r, offer.TaxClassID, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	owner := cart.RequestOwner(r)
	group, err := owner.QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	_, existing, err := owner.ConfigurationCapacity(r, id)
	if errors.Is(err, cart.ErrMergeLimit) {
		return web.Abort(409)
	}
	if err != nil {
		return web.Fail(err)
	}
	quantity := input.Quantity
	for _, q := range existing {
		quantity += q
	}
	if issue := offer.CheckQuantity(r, existing[offer.VariantID]+input.Quantity); issue != "" {
		return web.Invalid("quantity", issue)
	}
	unit, ok := offer.Promotion.Unit(offer.UnitCents, offer.VariantID, group.TierFor(int64(quantity)))
	totals, valid := tariff.CheckedLine(unit, input.Quantity)
	if !ok || !valid || input.Currency != tariff.Currency || input.UnitGross != strconv.FormatInt(tariff.Line(unit, 1).Gross, 10) {
		return web.Abort(409)
	}
	item := cart.Item{ProductID: id, VariantID: offer.VariantID, Quantity: input.Quantity}
	terms := cart.QuoteTerms{Prices: map[cart.ConfiguredKey]cart.LinePrice{item.ConfiguredKey(): {UnitCents: unit, OriginalUnitCents: unit}}}
	return download(r, input.Country, tariff.Currency, strconv.FormatInt(totals.Gross, 10), []cart.Item{item}, terms)
}
func download(r *web.Request, country, currency, expected string, items []cart.Item, terms cart.QuoteTerms) *web.Response {
	q, err := cart.QuoteItems(r, items, country, terms)
	if err != nil {
		return web.Fail(err)
	}
	for _, l := range q.Lines {
		if l.Issue != "" || l.Totals == nil {
			return web.Abort(422)
		}
	}
	if expected != strconv.FormatInt(q.Totals.Gross, 10) {
		return web.Abort(409)
	}
	d := documents.Lines(r, shoplocale.Text(r, "Preventivo", "Quotation"), currency, q.Lines, q.Totals)
	d.Notes = []string{shoplocale.Text(r, "Spedizione e costi di pagamento esclusi.", "Shipping and payment fees excluded.")}
	return documents.Download(r, d, "quote.pdf")
}
