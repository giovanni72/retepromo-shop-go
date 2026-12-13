package productcustomizations

import (
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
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
	Gross         int64  `json:"gross,string"`
	A3Gross       *int64 `json:"a3_gross,string"`
	SetupGross    int64  `json:"setup_gross,string"`
	Guaranteed    bool   `json:"guaranteed"`
}

// Quote prices the whole selection at a single quantity break without changing the cart.
func Quote(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Country string         `json:"country" transform:"uppercase"`
		Lines   []quantityLine `json:"lines"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Country != "" && !fiscal.ValidCountry(input.Country) {
		return web.Abort(400)
	}
	invalid := shoplocale.Text(r, "Controlla le quantità delle varianti selezionate.", "Check the quantities of the selected variants.")
	if len(input.Lines) == 0 {
		return web.Invalid("lines", invalid)
	}
	capacityError := func(remaining int) *web.Response {
		return web.Invalid("lines", fmt.Sprintf(shoplocale.Text(r, "Numero massimo di varianti ancora aggiungibili al carrello: %d.", "Maximum number of variants you can still add to this cart: %d."), remaining))
	}
	if len(input.Lines) > cart.ItemLimit {
		return capacityError(cart.ItemLimit)
	}
	quantities := make(map[int64]int, len(input.Lines))
	ids := make([]int64, 0, len(input.Lines))
	total := 0
	for _, line := range input.Lines {
		if line.VariantID <= 0 || line.Quantity < 1 || line.Quantity > catalog.MaxQuantity-total || quantities[line.VariantID] != 0 {
			return web.Invalid("lines", invalid)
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
	p, err := catalog.PublicProducts.WhereEq("slug", r.PathValue("slug")).WhereIn("id", db.Table("catalog_product_options").Select("product_id")).
		Select("id", "tax_class_id", "manage_stock", "minimum_quantity", "packs").First[product](r)
	if err != nil {
		return web.Fail(err)
	}
	type variant struct {
		ID, PriceCents int64
		SKU            string
		Stock          int
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", p.ID).WhereEq("active", true).WhereRaw("id IN (SELECT value::bigint FROM jsonb_array_elements_text(?::jsonb))", db.NewJSON(ids)).
		Select("id", "sku", "price_cents", "stock").Get[variant](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(variants) != len(ids) {
		return web.Invalid("lines", shoplocale.Text(r, "Una variante non è più disponibile.", "A variant is no longer available."))
	}
	tariff, err := fiscal.Resolve(r, p.TaxClassID, input.Country)
	if err != nil {
		return web.Fail(err)
	}
	owner := cart.RequestOwner(r)
	group, err := owner.QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	remaining, inCart, err := owner.ConfigurationCapacity(r, p.ID)
	if errors.Is(err, cart.ErrMergeLimit) {
		return web.Invalid("lines", shoplocale.Text(r, "Completa prima l’unione dei carrelli.", "Resolve the pending cart merge first."))
	}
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
	tier := group.TierFor(existing + int64(total))
	var goods int64
	for _, v := range variants {
		item := cart.Merchandise{ManageStock: p.ManageStock, Stock: v.Stock, MinimumQuantity: p.MinimumQuantity, Packs: p.Packs}
		qty := quantities[v.ID]
		limit := catalog.MaxQuantity
		if p.ManageStock {
			limit = min(limit, v.Stock)
		}
		available := max(0, limit-inCart[v.ID])
		available -= available % p.Packs
		if available < catalog.FirstQuantity(p.MinimumQuantity, p.Packs) {
			available = 0
		}
		if qty > available {
			return web.Invalid("lines", fmt.Sprintf(shoplocale.Text(r, "%s · Puoi aggiungere ancora %d pezzi.", "%s · You can add up to %d more pieces."), v.SKU, available))
		}
		if issue := item.CheckQuantity(r, qty); issue != "" {
			return web.Invalid("lines", v.SKU+" · "+issue)
		}
		goods += tariff.Line(tier.Unit(v.PriceCents), qty).Gross
	}
	offers, err := services.From(r).Configurator.Active().Offers(r, p.ID, total)
	if err != nil {
		return web.Fail(err)
	}
	options := make([]selectionPrice, 0, len(offers))
	for _, o := range offers {
		option := selectionPrice{AllowsUpload: o.AllowsUpload, CombinationID: o.ID, PositionID: o.PositionID, Position: o.Position, PositionImage: o.PositionImage, Technique: o.Technique,
			Gross: tariff.Line(o.TotalCents, 1).Gross, SetupGross: tariff.Line(o.SetupCents, 1).Gross, Guaranteed: o.GuaranteedApplied}
		if o.A3TotalCents != nil {
			option.A3Gross = new(tariff.Line(*o.A3TotalCents, 1).Gross)
		}
		options = append(options, option)
	}
	settings, err := checkout.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"artwork_required": settings.ArtworkRequired, "quantity": total, "goods_gross": fmt.Sprint(goods), "currency": tariff.Currency, "options": options})
}
