package cartitems

import (
	"go.laravel.com/web"

	"app/models"
	"app/support/cart"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/shoplocale"
)

type detailsInput struct {
	checkout.DetailsInput
	Revision *int64 `json:"cart_revision"`
}

func detailsFields(policy customerfields.Policy, countries []string) map[models.CustomerType]map[string]any {
	fields := map[models.CustomerType]map[string]any{}
	for _, kind := range []models.CustomerType{models.PrivateCustomer, models.BusinessCustomer} {
		shipping := customerfields.FormProps(policy, customerfields.Shipping, kind)
		shipping["countries"] = countries
		fields[kind] = map[string]any{
			"contact":  customerfields.FormProps(policy, customerfields.Account, kind),
			"shipping": shipping,
			"billing":  customerfields.FormProps(policy, customerfields.Billing, kind),
		}
	}
	return fields
}

func SaveAccountDetails(r *web.Request) *web.Response {
	var input detailsInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	currentOwner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	if pending {
		return web.Invalid("cart", shoplocale.Text(r, "Completa l’unione dei carrelli prima di proseguire.", "Finish merging the carts before continuing."))
	}
	if err := checkout.SaveDetails(r, currentOwner, input.Value(), input.Revision); err != nil {
		return web.Fail(err)
	}
	return shoplocale.Redirect(r, "checkout")
}

func AddressDetails(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	customer := models.CurrentCustomer(r)
	fields, err := checkout.AddressDetails(r, *customer, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(fields)
}
