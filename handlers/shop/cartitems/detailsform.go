package cartitems

import (
	"errors"
	"net/http"

	"go.laravel.com/web"

	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func SubmitDetailsForm(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		checkout.DetailsInput
		Revision  *int64 `json:"cart_revision"`
		AddressID *int64 `json:"address_id"`
		Action    string `json:"action"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	view := checkoutDetailsView{Details: input.Value()}
	if input.AddressID != nil {
		view.SavedAddressID = *input.AddressID
	}
	customer := models.CurrentCustomer(r)
	if customer != nil {
		if !customer.CanUseAccount() {
			return customerrecords.RequireAccountAccess(r, Checkout)
		}
		view.Details.Kind = customer.CustomerType
	}

	switch input.Action {
	case "address":
		if customer == nil {
			return web.Abort(http.StatusForbidden)
		}
		if view.SavedAddressID < 1 {
			view.Errors.Add("address", shoplocale.Text(r, "Scegli un indirizzo dalla rubrica.", "Select a saved address."))
			return renderCheckout(r, &view)
		}
		shipping, err := checkout.AddressDetails(r, *customer, view.SavedAddressID)
		if err != nil {
			return web.Fail(err)
		}
		view.Details.ApplyShipping(shipping)
		return renderCheckout(r, &view)
	case "refresh":
		return renderCheckout(r, &view)
	case "", "continue":
		if input.Revision == nil {
			return web.Abort(http.StatusBadRequest)
		}
		currentOwner, pending, err := cart.ResolveRequestOwner(r)
		if err != nil {
			return web.Fail(err)
		}
		if pending {
			view.Errors.Add("cart", shoplocale.Text(r, "Completa l’unione dei carrelli prima di proseguire.", "Finish merging the carts before continuing."))
			return renderCheckout(r, &view)
		}
		if err := checkout.SaveDetails(r, currentOwner, view.Details, input.Revision); err != nil {
			if invalid, ok := errors.AsType[*web.InputError](err); ok {
				view.Errors = invalid.Fields
				return renderCheckout(r, &view)
			}
			return web.Fail(err)
		}
		return shoplocale.Redirect(r, "checkout").WithStatus(http.StatusSeeOther)
	default:
		return web.Abort(http.StatusBadRequest)
	}
}
