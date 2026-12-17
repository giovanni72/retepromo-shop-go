package productprices

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"go.laravel.com/web"

	"app/support/cart"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/shoplocale"
)

func Show(r *web.Request) *web.Response {
	var query struct {
		VariantID int64  `json:"variant_id"`
		Quantity  int    `json:"quantity"`
		Country   string `json:"country" transform:"uppercase"`
	}
	if err := r.QueryInto(&query); err != nil {
		return web.Fail(err)
	}
	if query.VariantID < 0 || query.Quantity < 1 || query.Quantity > catalog.MaxQuantity ||
		(query.Country != "" && !fiscal.ValidCountry(query.Country)) {
		return web.Abort(400)
	}
	product, err := catalog.PublicProducts.WhereEq("slug", r.PathValue("slug")).Value[int64](r, "id")
	if err != nil {
		return web.Fail(err)
	}
	offer, err := cart.Lookup(r, product, query.VariantID)
	if errors.Is(err, cart.ErrUnavailable) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	tariff, err := fiscal.Resolve(r, offer.TaxClassID, query.Country)
	if err != nil {
		return web.Fail(err)
	}
	owner := cart.RequestOwner(r)
	group, err := owner.QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	totals, err := owner.PreviewUnit(r, group, product, query.Quantity, offer.UnitCents, offer.VariantID, offer.Promotion, tariff)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(totals)
}

func Store(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Quantity int `json:"quantity"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Quantity < 1 || input.Quantity > catalog.MaxQuantity {
		return web.Invalid("quantity", shoplocale.Text(r, "Inserisci una quantità valida.", "Enter a valid quantity."))
	}
	query := url.Values{"quantity": {strconv.Itoa(input.Quantity)}}
	for _, field := range []string{"country", "value_1", "value_2", "value_3", "photo"} {
		if value := r.URL.Query().Get(field); value != "" {
			query.Set(field, value)
		}
	}
	product := "/products/" + url.PathEscape(r.PathValue("slug"))
	return web.Redirect(shoplocale.For(r).Path(shoplocale.Current(r), product+"?"+query.Encode())).WithStatus(http.StatusSeeOther)
}
