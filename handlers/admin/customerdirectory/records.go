package customerdirectory

import (
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/customerfields"
	"app/support/customerrecords"
	"app/support/fiscal"
)

func Address(r *web.Request) *web.Response {
	customer, err := findCustomer(r)
	if err != nil {
		return web.Fail(err)
	}
	editor := customerrecords.Editor{CustomerID: customer.ID, Administrative: true}
	stored := customerrecords.Address{}
	if r.PathValue("address") != "" {
		addressID, err := r.PathInt("address")
		if err != nil || addressID < 1 {
			return web.Abort(404)
		}
		stored, err = editor.Address(r, addressID)
		if err != nil {
			return web.Fail(err)
		}
	}
	policy, err := editor.Policy(r)
	if err != nil {
		return web.Fail(err)
	}
	values := policy.Visible(customerfields.Shipping, customer.CustomerType, stored.Data.V)
	if stored.ID == 0 {
		settings, err := fiscal.Load(r)
		if err != nil {
			return web.Fail(err)
		}
		values["shipping_country"] = settings.Country
	}
	return inertia.Render("Admin/Customers/AddressForm", inertia.Props{
		"customer": customer, "address": stored, "values": values,
		"fieldSettings": customerfields.FormProps(policy, customerfields.Shipping, customer.CustomerType),
	})
}

func StoreAddress(r *web.Request) *web.Response { return saveAddress(r, 0) }

func UpdateAddress(r *web.Request) *web.Response {
	id, err := r.PathInt("address")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return saveAddress(r, id)
}

func saveAddress(r *web.Request, addressID int64) *web.Response {
	editor, err := customerEditor(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[customerrecords.AddressForm]()
	if err != nil {
		return web.Fail(err)
	}
	return saved(r, editor.CustomerID, "addresses", lang.Get(r, "Address saved."), editor.SaveAddress(r, addressID, form))
}

func DeleteAddress(r *web.Request) *web.Response {
	editor, err := customerEditor(r)
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("address")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	return saved(r, editor.CustomerID, "addresses", "Indirizzo rimosso.", editor.DeleteAddress(r, id, input.Revision))
}

func UpdateBilling(r *web.Request) *web.Response {
	editor, err := customerEditor(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Bind[customerrecords.BillingForm]()
	if err != nil {
		return web.Fail(err)
	}
	return saved(r, editor.CustomerID, "billing", lang.Get(r, "Billing details updated."), editor.SaveBilling(r, form))
}

func DeleteBilling(r *web.Request) *web.Response {
	editor, err := customerEditor(r)
	if err != nil {
		return web.Fail(err)
	}
	var input struct {
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	return saved(r, editor.CustomerID, "billing", lang.Get(r, "Billing details removed."), editor.DeleteBilling(r, input.Revision))
}

func customerEditor(r *web.Request) (customerrecords.Editor, error) {
	id, err := r.PathInt("customer")
	if err != nil || id < 1 {
		return customerrecords.Editor{}, web.Errorf(404, "Cliente inesistente.")
	}
	return customerrecords.Editor{CustomerID: id, Administrative: true}, nil
}
