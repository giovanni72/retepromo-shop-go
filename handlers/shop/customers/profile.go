package customers

import (
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/customerfields"
)

func Show(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	profile := publicProfile(policy, customer)
	var phone *string
	if value := profile["account_phone"]; value != "" {
		phone = &value
	}
	return inertia.Render("Shop/Account", inertia.Props{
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
	ProfileFields
	Revision *int64 `json:"revision"`
}

func (f *ProfileForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.CustomerType, rule.Required, rule.In(models.PrivateCustomer, models.BusinessCustomer).Message("Seleziona Privato o Azienda.")),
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
	return inertia.Render("Shop/Customer/Profile", inertia.Props{
		"customerType": customer.CustomerType, "revision": customer.Revision,
		"fields": customerfields.Fields(customerfields.Account), "choices": policy.Choices(customerfields.Account),
		"profile": publicProfile(policy, customer),
	})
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
	values["customer_type"] = form.CustomerType
	values["revision"] = *form.Revision + 1
	values["updated_at"] = date.Now(r)
	updated, err := db.Table("customers").WhereEq("id", customer.ID).WhereEq("active", true).
		WhereEq("revision", *form.Revision).Update(r, values)
	if err != nil {
		return web.Fail(err)
	}
	if updated == 0 {
		return web.Invalid("revision", "I tuoi dati sono cambiati. Ricarica la pagina prima di riprovare.")
	}
	inertia.Flash(r, "toast", "Dati del profilo salvati.")
	return web.RedirectRoute("dashboard")
}

func publicProfile(policy customerfields.Policy, customer *models.Customer) map[string]string {
	stored := map[string]any{
		"first_name": customer.FirstName, "last_name": customer.LastName, "email": customer.Email,
	}
	if customer.Phone != nil {
		stored["account_phone"] = *customer.Phone
	}
	return policy.Visible(customerfields.Account, customer.CustomerType, stored)
}
