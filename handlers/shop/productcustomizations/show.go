package productcustomizations

import (
	"go.laravel.com/web"

	protocol "app/internal/configprotocol"
	"app/services"
	"app/support/catalog"
	"app/support/customization"
	"app/support/fiscal"
)

func Show(r *web.Request) *web.Response {
	var query struct {
		Quantity int `json:"quantity"`
	}
	if err := r.QueryInto(&query); err != nil {
		return web.Fail(err)
	}
	if query.Quantity < 1 || query.Quantity > catalog.MaxQuantity {
		return web.Abort(400)
	}
	id, err := catalog.PublicProducts.WhereEq("slug", r.PathValue("slug")).Value[int64](r, "id")
	if err != nil {
		return web.Fail(err)
	}
	engine := services.From(r).Configurator.Active()
	snapshot, err := customization.Snapshot(r, id)
	if err != nil {
		return web.Fail(err)
	}
	result, err := engine.Evaluate(r, protocol.Request{Operation: "offers", Catalog: snapshot, Runs: []protocol.Run{{Quantity: query.Quantity}}})
	if err != nil {
		return web.Abort(503)
	}
	if err := customization.Translate(r, &result); err != nil {
		return web.Fail(err)
	}
	minimum, offers := result.Minimum, result.Offers
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"minimum_quantity": minimum, "quantity": query.Quantity, "currency": settings.Currency, "price_mode": settings.PriceMode, "offers": offers})
}
