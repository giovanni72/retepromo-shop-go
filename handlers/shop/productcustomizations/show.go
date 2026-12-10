package productcustomizations

import (
	"app/support/catalog"
	"app/support/customization"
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
	type printableProduct struct {
		ID      int64
		Minimum *int
	}
	product, err := catalog.PublicProducts.WhereEq("slug", r.PathValue("slug")).Select("id").
		SelectRaw(`(SELECT a.minimum FROM product_print_codes a JOIN print_codes c ON c.id=a.code_id AND c.active
            WHERE a.product_id=catalog_products.id AND EXISTS (SELECT 1 FROM catalog_product_options WHERE product_id=a.product_id)) AS minimum`).
		First[printableProduct](r)
	if err != nil {
		return web.Fail(err)
	}
	offers, err := customization.Offers(r, product.ID, query.Quantity)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"minimum_quantity": product.Minimum, "quantity": query.Quantity, "currency": settings.Currency, "price_mode": settings.PriceMode, "offers": offers})
}
