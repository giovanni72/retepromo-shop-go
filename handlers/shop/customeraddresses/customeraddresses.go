package customeraddresses

import (
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/cart"
	"app/support/customerfields"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Index(r *web.Request) *web.Response {
	addresses, err := editor(r).AddressSummaries(r, models.CurrentCustomer(r).CustomerType)
	if err != nil {
		return web.Fail(err)
	}
	owner, pending, err := cart.ResolveRequestOwner(r)
	if err != nil {
		return web.Fail(err)
	}
	current, err := owner.Find(db.Writer(r), false)
	if err != nil {
		return web.Fail(err)
	}
	var revision *int64
	if !pending && current.ID != 0 && len(addresses) != 0 {
		hasItems, err := cart.Items.WhereEq("cart_id", current.ID).Exists(db.Writer(r))
		if err != nil {
			return web.Fail(err)
		}
		if hasItems {
			revision = &current.Revision
		}
	}
	return inertia.Render("Shop/Customer/Addresses", inertia.Props{
		"addresses": addresses, "limit": customerrecords.AddressLimit, "csrfToken": r.Session().Token(),
		"cartRevision": revision, "mergePending": pending,
	})
}

func Create(r *web.Request) *web.Response {
	return renderForm(r, customerrecords.Address{})
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	stored, err := editor(r).Address(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return renderForm(r, stored)
}

func renderForm(r *web.Request, stored customerrecords.Address) *web.Response {
	customer := models.CurrentCustomer(r)
	policy, err := editor(r).Policy(r)
	if err != nil {
		return web.Fail(err)
	}
	values := policy.Visible(customerfields.Shipping, customer.CustomerType, stored.Data.V)
	if stored.ID == 0 {
		values["shipping_country"] = "IT"
	}
	label, isDefault := stored.Label, stored.IsDefault
	if oldLabel, present := r.Session().OldInput("label"); present {
		label, _ = oldLabel.(string)
		isDefault = customerrecords.OldCheckbox(r, "is_default")
	}
	return inertia.Render("Shop/Customer/AddressForm", inertia.Props{
		"address": stored, "values": customerrecords.RestoreValues(r, "values.", values), "csrfToken": r.Session().Token(),
		"draft":         inertia.Props{"label": label, "isDefault": isDefault, "revision": customerrecords.FormRevision(r, &stored.Revision)},
		"fieldSettings": customerfields.FormProps(policy, customerfields.Shipping, customer.CustomerType),
		"fromCheckout":  stored.ID == 0 && r.URL.Query().Get("checkout") == "1",
	})
}

func Store(r *web.Request) *web.Response { return save(r, 0) }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	if id <= 0 {
		return web.Abort(404)
	}
	return save(r, id)
}

func save(r *web.Request, id int64) *web.Response {
	form, err := r.Validate[customerrecords.AddressForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := editor(r).SaveAddress(r, id, form); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", shoplocale.Text(r, "Indirizzo salvato.", "Address saved."))
	if id == 0 && r.URL.Query().Get("checkout") == "1" {
		return shoplocale.Redirect(r, "checkout")
	}
	return shoplocale.Redirect(r, "customer.addresses")
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if err := editor(r).DeleteAddress(r, id, input.Revision); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", shoplocale.Text(r, "Indirizzo rimosso.", "Address removed."))
	return shoplocale.Redirect(r, "customer.addresses")
}

func editor(r *web.Request) customerrecords.Editor {
	return customerrecords.Editor{CustomerID: models.CurrentCustomer(r).ID}
}
