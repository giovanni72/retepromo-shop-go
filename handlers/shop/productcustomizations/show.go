package productcustomizations

import (
	"app/services"
	"app/support/catalog"
	"app/support/fiscal"
	"go.laravel.com/web"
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
	minimum, err := engine.Minimum(r, id)
	if err != nil {
		return web.Fail(err)
	}
	offers, err := engine.Offers(r, id, query.Quantity)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"minimum_quantity": minimum, "quantity": query.Quantity, "currency": settings.Currency, "price_mode": settings.PriceMode, "offers": offers})
}
