package productcustomizations

import (
	texts "app/resources/translations"
	"errors"
	"fmt"
	"math"

	"go.laravel.com/db"

	"go.laravel.com/web"

	protocol "app/internal/configprotocol"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/shoplocale"
)

type quantityLine struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int   `json:"quantity"`
}
type selectionPrice struct {
	AllowsUpload  bool   `json:"allows_upload"`
	PositionImage string `json:"position_image"`
	CombinationID int64  `json:"combination_id"`
	PositionID    int64  `json:"position_id"`
	Position      string `json:"position"`
	Technique     string `json:"technique"`
	Net           int64  `json:"net,string"`
	A3Net         *int64 `json:"a3_net,string"`
	Gross         int64  `json:"gross,string"`
	A3Gross       *int64 `json:"a3_gross,string"`
	SetupGross    int64  `json:"setup_gross,string"`
	Guaranteed    bool   `json:"guaranteed"`
}

// Quote prices the whole selection at a single quantity break without changing the cart.
func Quote(r *web.Request) *web.Response {
	input, err := r.Bind[quoteInput]()
	if err != nil {
		return web.Fail(err)
	}
	return price(r, input, nil, nil)
}

type quoteInput struct {
	Document *documentRequest `json:"document"`
	Country  string           `json:"country" transform:"uppercase"`
	Lines    []quantityLine   `json:"lines"`
}

type NativeQuote struct {
	*protocol.NativePage
	Render func(map[string]string) *web.Response
}

func Native(r *web.Request, page *NativeQuote) *web.Response {
	input := quoteInput{Country: page.Country}
	for _, v := range page.Variants {
		if v.Quantity != 0 {
			input.Lines = append(input.Lines, quantityLine{v.ID, v.Quantity})
		}
	}
	if (page.Step == "review" || page.Step == "print" || page.Step == "refresh") && page.Error == "" {
		return price(r, input, page, nil)
	}
	return renderNative(r, page)
}

func renderNative(r *web.Request, page *NativeQuote) *web.Response {
	engine := services.From(r).Configurator.Active()
	if engine != nil {
		out, err := engine.Evaluate(r, protocol.Request{Operation: "native", Native: page.NativePage})
		if err == nil && out.HTML["wizard"] != "" {
			return page.Render(out.HTML)
		}
	}
	// The HTML enhancement must not prevent ordinary purchases on the product page.
	if r.Method == "GET" && r.PathValue("digest") == "" {
		return page.Render(nil)
	}
	return web.Abort(503)
}

func DraftQuote(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Country  string                  `json:"country"`
		Lines    []quantityLine          `json:"lines"`
		Document *documentRequest        `json:"document"`
		Draft    checkout.DraftSelection `json:"draft"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	return price(r, quoteInput{Country: input.Country, Lines: input.Lines, Document: input.Document}, nil, &input.Draft)
}

func price(r *web.Request, input quoteInput, page *NativeQuote, draft *checkout.DraftSelection) *web.Response {
	reject := func(message string) *web.Response {
		if page != nil {
			page.Error = message
			page.Step = "quantity"
			return renderNative(r, page)
		}
		return web.Invalid("lines", message)
	}
	if input.Country != "" && !fiscal.ValidCountry(input.Country) {
		return web.Abort(400)
	}
	invalid := texts.Get(r, "Check the quantities of the selected variants.")
	if len(input.Lines) == 0 {
		return reject(invalid)
	}
	capacityError := func(remaining int) *web.Response {
		return reject(fmt.Sprintf(texts.Get(r, "Maximum number of variants you can still add to this cart: %d."), remaining))
	}
	if len(input.Lines) > cart.ItemLimit {
		return capacityError(cart.ItemLimit)
	}
	quantities := make(map[int64]int, len(input.Lines))
	ids := make([]int64, 0, len(input.Lines))
	total := 0
	for _, line := range input.Lines {
		if line.VariantID <= 0 || line.Quantity < 1 || line.Quantity > catalog.MaxQuantity-total || quantities[line.VariantID] != 0 {
			return reject(invalid)
		}
		quantities[line.VariantID] = line.Quantity
		ids = append(ids, line.VariantID)
		total += line.Quantity
	}
	type product struct {
		ID, TaxClassID         int64
		ManageStock            bool
		MinimumQuantity, Packs int
	}
	products := catalog.PublicProducts
	if draft != nil {
		id, err := r.PathInt("product")
		if err != nil {
			return web.Fail(err)
		}
		products = products.WhereEq("id", id)
	} else {
		products = products.WhereEq("slug", r.PathValue("slug"))
	}
	p, err := products.WhereIn("id", db.Table("catalog_product_options").Select("product_id")).
		Select("id", "tax_class_id", "manage_stock", "minimum_quantity", "packs").First[product](r)
	if err != nil {
		return web.Fail(err)
	}
	type variant struct {
		ID, PriceCents, Revision int64
		SKU                      string
		Stock                    int
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", p.ID).WhereEq("active", true).WhereRaw("id IN (SELECT value::bigint FROM jsonb_array_elements_text(?::jsonb))", db.NewJSON(ids)).
		Select("id", "sku", "price_cents", "stock", "revision").Get[variant](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(variants) != len(ids) {
		return reject(texts.Get(r, "A variant is no longer available."))
	}
	tariff, err := fiscal.Resolve(r, p.TaxClassID, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	var credits map[cart.ItemKey]int
	var owner cart.Owner
	var remaining int
	var inCart map[int64]int
	if draft != nil {
		id, err := r.PathInt("draft")
		if err != nil {
			return web.Fail(err)
		}
		q, err := draft.Quantities(r, id, p.ID)
		if err != nil {
			return web.Fail(err)
		}
		credits = q.Credits
		remaining, inCart = q.Remaining, q.Existing
		if q.CustomerID != nil {
			owner.CustomerID = *q.CustomerID
		}
		for i, v := range variants {
			variants[i].Stock += q.Credits[cart.ItemKey{ProductID: p.ID, VariantID: v.ID}]
		}
	} else {
		owner = cart.RequestOwner(r)
		remaining, inCart, err = owner.ConfigurationCapacity(r, p.ID)
		if errors.Is(err, cart.ErrMergeLimit) {
			return reject(texts.Get(r, "Resolve the pending cart merge first."))
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	group, err := owner.QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	if len(input.Lines) > remaining {
		return capacityError(remaining)
	}
	var existing int64
	for _, quantity := range inCart {
		existing += int64(quantity)
	}
	promos, err := catalog.ActivePromotions(r, []int64{p.ID})
	if err != nil {
		return web.Fail(err)
	}
	tier := group.TierFor(existing + int64(total))
	snapshot, err := customization.Snapshot(r, p.ID)
	if err != nil {
		return web.Fail(err)
	}
	in := protocol.Request{Operation: "quote", Catalog: snapshot, Minimum: p.MinimumQuantity, Packs: p.Packs, ManageStock: p.ManageStock, Existing: existing, Currency: tariff.Currency, PriceMode: tariff.PriceMode, DiscountBP: tier.BasisPoints}
	for _, v := range variants {
		unit, valid := promos[p.ID].Unit(v.PriceCents, v.ID, tier)
		if _, ok := tariff.CheckedLine(unit, quantities[v.ID]); !valid || !ok {
			return reject(texts.Get(r, "The line total exceeds the supported limit."))
		}
		in.Variants = append(in.Variants, protocol.Variant{ID: v.ID, SKU: v.SKU, Revision: v.Revision, UnitCents: unit, Stock: v.Stock, InCart: inCart[v.ID], Quantity: quantities[v.ID]})
	}
	result, err := services.From(r).Configurator.Active().Evaluate(r, in)
	if err != nil {
		return web.Abort(503)
	}
	if issue := result.Issue; issue != nil {
		return reject(issue.SKU + " · " + issueMessage(r, issue))
	}
	if len(result.Goods) != len(in.Variants) || result.Quantity != total || result.MerchandiseQuantity != existing+int64(total) {
		return web.Abort(503)
	}
	var goods, goodsNet int64
	for i, line := range result.Goods {
		v := in.Variants[i]
		if line.VariantID != v.ID || line.UnitCents != v.UnitCents || line.Quantity != v.Quantity {
			return web.Abort(503)
		}
		gross := tariff.Line(line.UnitCents, line.Quantity).Gross
		if gross > math.MaxInt64-goods {
			return reject(texts.Get(r, "The total exceeds the supported limit."))
		}
		goods += gross
		goodsNet += tariff.Line(line.UnitCents, line.Quantity).Net
	}
	if input.Document != nil {
		revision := customization.Revision(snapshot, quantities, in.Variants)
		if revision != input.Document.Revision || tariff.Currency != input.Document.Currency {
			return web.Abort(409)
		}
		return configuredDocument(r, input, p.ID, in.Variants, credits)
	}
	if err := customization.Translate(r, &result); err != nil {
		return web.Fail(err)
	}
	offers := result.Offers
	options := make([]selectionPrice, 0, len(offers))
	for _, o := range offers {
		option := selectionPrice{AllowsUpload: o.AllowsUpload, CombinationID: o.ID, PositionID: o.PositionID, Position: o.Position, PositionImage: o.PositionImage, Technique: o.Technique,
			Net: tariff.Line(o.TotalCents, 1).Net, Gross: tariff.Line(o.TotalCents, 1).Gross, SetupGross: tariff.Line(o.SetupCents, 1).Gross, Guaranteed: o.GuaranteedApplied}
		if o.A3TotalCents != nil {
			option.A3Net = new(tariff.Line(*o.A3TotalCents, 1).Net)
			option.A3Gross = new(tariff.Line(*o.A3TotalCents, 1).Gross)
		}
		options = append(options, option)
	}
	if page != nil {
		page.Revision = customization.Revision(snapshot, quantities, in.Variants)
		page.Required = snapshot.ArtworkRequired
		page.Quantity = total
		page.GoodsNet = goodsNet
		page.Goods = goods
		for _, o := range options {
			option := protocol.NativeOption{Net: o.Net, ID: o.CombinationID, PositionID: o.PositionID, Position: o.Position, Technique: o.Technique, Image: o.PositionImage, Gross: o.Gross, A3: o.A3Gross, Upload: o.AllowsUpload}
			if o.A3Net != nil {
				option.A3Net = *o.A3Net
			}
			page.Options = append(page.Options, option)
		}
		return renderNative(r, page)
	}
	return web.JSON(map[string]any{"revision": customization.Revision(snapshot, quantities, in.Variants), "rules_version": result.Version, "artwork_required": snapshot.ArtworkRequired, "quantity": total, "goods_net": fmt.Sprint(goodsNet), "goods_gross": fmt.Sprint(goods), "currency": tariff.Currency, "options": options})
}

// Module messages arrive in Italian and English. The English text is also the translation key.
func issueMessage(r *web.Request, issue *protocol.Issue) string {
	var available int
	if _, err := fmt.Sscanf(issue.English, "You can add up to %d more pieces.", &available); err == nil {
		return fmt.Sprintf(texts.Get(r, "You can add up to %d more pieces."), available)
	}
	if message := texts.Get(r, issue.English); message != issue.English {
		return message
	}
	return shoplocale.Text(r, issue.Message, issue.English)
}
