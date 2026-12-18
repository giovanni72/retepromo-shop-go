package customerbilling

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Edit(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	editor := customerrecords.Editor{CustomerID: customer.ID}
	stored, err := editor.Billing(r)
	if err != nil {
		return web.Fail(err)
	}
	policy, err := editor.Policy(r)
	if err != nil {
		return web.Fail(err)
	}
	values := policy.Visible(customerfields.Billing, customer.CustomerType, stored.Data.V)
	if stored.Revision == nil {
		values["billing_country"] = "IT"
	}
	if _, submitted := r.Session().OldInput("values"); submitted {
		stored.InvoiceRequested = customerrecords.OldCheckbox(r, "invoice_requested")
	}
	stored.Revision = customerrecords.FormRevision(r, stored.Revision)
	return inertia.Render("Shop/Customer/Billing", inertia.Props{
		"billing": stored, "values": customerrecords.RestoreValues(r, "values.", values),
		"customerType": customer.CustomerType, "csrfToken": r.Session().Token(),
		"fieldSettings": customerfields.FormProps(policy, customerfields.Billing, customer.CustomerType),
	})
}

func Update(r *web.Request) *web.Response {
	form, err := r.Bind[customerrecords.BillingForm]()
	if err != nil {
		return web.Fail(err)
	}
	editor := customerrecords.Editor{CustomerID: models.CurrentCustomer(r).ID}
	if err := editor.SaveBilling(r, form); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", shoplocale.Text(r, "Dati di fatturazione salvati.", "Billing details saved."))
	return shoplocale.Redirect(r, "dashboard")
}
