package customers

import (
	texts "app/resources/translations"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/customerrecords"
	"app/support/operationlog"
	"app/support/shoplocale"
)

func Show(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	profile := publicProfile(policy, customer, customer.CustomerType)
	var phone *string
	if value := profile["account_phone"]; value != "" {
		phone = &value
	}
	query := checkout.CustomerOrders(r, customer.ID, services.From(r).ConfiguratorViews() != nil)
	counts, err := checkout.CustomerCounts(r, query)
	if err != nil {
		return web.Fail(err)
	}
	orders, err := query.OrderByDesc("id").Limit(3).Get[checkout.CustomerSummary](r)
	if err != nil {
		return web.Fail(err)
	}
	editor := customerrecords.Editor{CustomerID: customer.ID}
	addresses, err := editor.AddressSummaries(r, customer.CustomerType)
	if err != nil {
		return web.Fail(err)
	}
	var address *customerrecords.AddressSummary
	if len(addresses) != 0 {
		address = &addresses[0]
	}
	stored, err := editor.Billing(r)
	if err != nil {
		return web.Fail(err)
	}
	var billing any
	if stored.Revision != nil {
		billing = policy.Visible(customerfields.Billing, customer.CustomerType, stored.Data.V)
	}
	return inertia.Render("Shop/Account", inertia.Props{
		"orderCounts": counts, "orders": orders, "address": address, "addressCount": len(addresses), "billing": billing,
		"csrfToken": r.Session().Token(),
		"profile": map[string]any{
			"firstName": profile["first_name"],
			"lastName":  profile["last_name"],
			"email":     customer.Email,
			"phone":     phone,
			"type":      customer.CustomerType,
		},
	})
}

type ProfileFields struct {
	CustomerType models.CustomerType           `json:"customer_type"`
	FirstName    validation.Sometimes[*string] `json:"first_name"`
	LastName     validation.Sometimes[*string] `json:"last_name"`
	AccountPhone validation.Sometimes[*string] `json:"account_phone"`
	Phone        validation.Sometimes[*string] `json:"phone"`
}

type ProfileForm struct {
	PreferredLocale *string `json:"preferred_locale"`
	ProfileFields
	Revision *int64 `json:"revision"`
}

func (f *ProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CustomerType, rule.Required, rule.In(models.PrivateCustomer, models.BusinessCustomer).Message("Select Individual or Business.")),
		rule.Field(&f.Revision, rule.Required, rule.Min(0)),
	)
}

func (f *ProfileFields) profileValues(email string) map[string]string {
	phone := f.AccountPhone
	if !phone.Present {
		phone = f.Phone
	}
	values := map[string]string{"email": email}
	for key, field := range map[string]validation.Sometimes[*string]{"first_name": f.FirstName, "last_name": f.LastName, "account_phone": phone} {
		if field.Present {
			values[key] = ""
			if field.Value != nil {
				values[key] = *field.Value
			}
		}
	}
	return values
}

func Edit(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	kind := customer.CustomerType
	switch old := models.CustomerType(authforms.OldText(r, "customer_type")); old {
	case models.PrivateCustomer, models.BusinessCustomer:
		kind = old
	}
	values := customerrecords.RestoreValues(r, "", publicProfile(policy, customer, kind))
	values["email"] = customer.Email
	return inertia.Render("Shop/Customer/Profile", inertia.Props{
		"customerType": kind, "revision": customerrecords.FormRevision(r, &customer.Revision),
		"fields": customerfields.Fields(customerfields.Account), "choices": policy.Choices(customerfields.Account),
		"preferredLocale": customer.PreferredLocale, "profile": values, "csrfToken": r.Session().Token(),
	})
}

func RefreshProfileFields(r *web.Request) *web.Response {
	form, err := r.Bind[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}
	old := map[string]any{"customer_type": form.CustomerType, "revision": form.Revision}
	for field, value := range form.profileValues("") {
		if field != "email" {
			old[field] = value
		}
	}
	r.Session().FlashInput(old)
	return shoplocale.Redirect(r, "customer.profile").WithStatus(http.StatusSeeOther)
}

func Update(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	form, err := r.Validate[ProfileForm]()
	if err != nil {
		return web.Fail(err)
	}
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	values, invalid := policy.Values(customerfields.Account, form.CustomerType, form.profileValues(customer.Email))
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	delete(values, "email")
	if phone, visible := values["account_phone"]; visible {
		if phone == "" {
			phone = nil
		}
		values["phone"] = phone
		delete(values, "account_phone")
	}
	if form.PreferredLocale != nil {
		if *form.PreferredLocale != "" && !shoplocale.For(r).Enabled(*form.PreferredLocale) {
			return web.Invalid("preferred_locale", texts.Get(r, "Choose an enabled language."))
		}
		values["preferred_locale"] = *form.PreferredLocale
	}
	values["customer_type"] = form.CustomerType
	values["revision"] = *form.Revision + 1
	values["updated_at"] = date.Now(r)
	updated, err := operationlog.UpdateOne(r, db.Table("customers").WhereEq("id", customer.ID).WhereEq("active", true).
		WhereEq("revision", *form.Revision), values)
	if err != nil {
		return web.Fail(err)
	}
	if updated == 0 {
		return web.Invalid("revision", texts.Get(r, "Your data has changed. Reload the page before retrying."))
	}
	inertia.Flash(r, "toast", texts.Get(r, "Profile data saved."))
	return shoplocale.Redirect(r, "dashboard")
}

func publicProfile(policy customerfields.Policy, customer *models.Customer, kind models.CustomerType) map[string]string {
	stored := map[string]any{
		"first_name": customer.FirstName, "last_name": customer.LastName, "email": customer.Email,
	}
	if customer.Phone != nil {
		stored["account_phone"] = *customer.Phone
	}
	return policy.Visible(customerfields.Account, kind, stored)
}
