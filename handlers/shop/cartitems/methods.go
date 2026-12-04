package cartitems

import (
	"go.laravel.com/web"

	"app/support/cart"
	"app/support/checkout"
	"app/support/shoplocale"
)

func SaveMethods(r *web.Request) *web.Response {
	var input struct {
		ShippingID int64  `json:"shipping"`
		PaymentID  int64  `json:"payment"`
		Revision   *int64 `json:"cart_revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.ShippingID < 0 || input.PaymentID < 0 {
		return web.Invalid("methods", shoplocale.Text(r, "Scegli metodi di consegna e pagamento validi.", "Choose valid shipping and payment methods."))
	}
	currentOwner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	if pending {
		return web.Invalid("cart", shoplocale.Text(r, "Completa l’unione dei carrelli prima di proseguire.", "Finish merging the carts before continuing."))
	}
	changed, err := checkout.SaveMethods(r, currentOwner, checkout.Selection{ShippingID: input.ShippingID, PaymentID: input.PaymentID}, input.Revision)
	if err != nil {
		return web.Fail(err)
	}
	if changed {
		return shoplocale.Redirect(r, "checkout", "methods_changed", 1)
	}
	return shoplocale.Redirect(r, "checkout")
}
