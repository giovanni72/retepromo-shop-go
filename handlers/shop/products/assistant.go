package products

import (
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storefront"
)

type AssistantConversation struct{}

func (AssistantConversation) Store(r *web.Request) *web.Response {
	if !services.From(r).CommercialAssistant && shops.CurrentCatalogOperator(r) == nil {
		return web.Abort(404)
	}
	in, err := r.Bind[shopmodules.ConversationInput]()
	if err != nil {
		return web.Fail(err)
	}
	if len(in.Catalogue) != 0 || !in.Valid() || !shoplocale.Known(in.Locale) {
		return web.Abort(422)
	}
	needs := shoppingNeeds(in)
	in.Catalogue, err = shoppingFamilies(r, in, needs)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"conversation": in, "quantity": needs.Quantity}).WithHeader("Cache-Control", "private, no-store")
}

// The assistant uses the same public listing, variants and price schedule as the store.
type AssistantProducts struct{}

func (AssistantProducts) Index(r *web.Request) *web.Response {
	if !services.From(r).CommercialAssistant && shops.CurrentCatalogOperator(r) == nil {
		return web.Abort(404)
	}
	input, err := r.Query[searchInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.normalize() || !input.validPage() {
		return web.Abort(422)
	}
	group, err := cart.RequestOwner(r).QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	listing, err := storefront.ListProducts(r, input.CatalogFilters, r.Page(6), storefront.Search, group.Tiers)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"items": listing.Page.Items(), "total": listing.Page.Total(), "page": listing.Page.CurrentPage(), "last": listing.Page.LastPage()})
}

func (AssistantProducts) Show(r *web.Request) *web.Response {
	svc := services.From(r)
	if !svc.CommercialAssistant && shops.CurrentCatalogOperator(r) == nil {
		return web.Abort(404)
	}
	if !svc.ConfiguratorReady(r) {
		return web.Abort(503)
	}
	p, err := catalog.PublicProducts.WhereEq("slug", r.PathValue("slug")).Select("id", "slug", "minimum_quantity", "packs", "manage_stock").First[product](r)
	if err != nil {
		return web.Fail(err)
	}
	english := storefront.Locale(r) == "en"
	axes, err := productAxes(r, p.ID, english)
	if err != nil {
		return web.Fail(err)
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", p.ID).WhereEq("active", true).Select("id", "sku", "value_ids", "stock").SelectRaw(storefront.ImageColumn).OrderBy("sku").Get[variant](r)
	if err != nil {
		return web.Fail(err)
	}
	if err = axisValues(r, p.ID, english, axes, variants); err != nil {
		return web.Fail(err)
	}
	appendColorPhotos(nil, axes, variants)
	_, inCart, err := cart.RequestOwner(r).ConfigurationCapacity(r, p.ID)
	if err != nil {
		return web.Fail(err)
	}
	type choice struct {
		ID     int64   `json:"id"`
		SKU    string  `json:"sku"`
		Values []int64 `json:"values"`
		Limit  int     `json:"limit"`
	}
	rows := []choice{}
	for _, v := range variants {
		stock := v.Stock
		if !p.ManageStock {
			stock = catalog.MaxQuantity
		}
		rows = append(rows, choice{v.ID, v.SKU, v.ValueIDs.V, catalog.QuantityLimit(stock, inCart[v.ID], p.MinimumQuantity, p.Packs)})
	}
	families, err := db.Table("catalog_product_colors").WhereEq("product_id", p.ID).Select("value_id").SelectRaw("to_jsonb(families) AS families").Get[struct {
		ValueID  int64             `json:"value_id" db:"value_id"`
		Families db.JSON[[]string] `json:"families"`
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"axes": axes, "variants": rows, "colors": families, "minimum": catalog.FirstQuantity(p.MinimumQuantity, p.Packs), "pack": p.Packs, "managed": p.ManageStock, "version": svc.ConfiguratorViews().Digest})
}
