package checkoutaddresses

import (
	"net/http"

	"go.laravel.com/web"

	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/support/shoplocale"
)

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		CartRevision *int64 `json:"cart_revision"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	_, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	if pending {
		return web.Invalid("cart", shoplocale.Text(r, "Completa l’unione dei carrelli prima di proseguire.", "Finish merging the carts before continuing."))
	}
	if err := checkout.UseSavedAddress(r, *models.CurrentCustomer(r), id, form.CartRevision); err != nil {
		return web.Fail(err)
	}
	return shoplocale.Redirect(r, "checkout").WithStatus(http.StatusSeeOther)
}
