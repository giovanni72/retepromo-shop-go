package customers

import (
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/handlers/shop/verification"
	"app/models"
	"app/support/customerfields"
	"app/support/customerrecords"
	"app/support/customerregistration"
	"app/support/shoplocale"
)

type Registration struct {
	ProfileFields
	Email                string `json:"email" transform:"lowercase"`
	Password             string `json:"password"`
	PasswordConfirmation string `json:"password_confirmation"`
}

func (f *Registration) Rules(r *web.Request) (validation.Rules, error) {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message(lang.Get(r, "Enter your email address.")),
			rule.Email.Message(lang.Get(r, "Enter a valid email address.")),
			rule.Max(254).Message(lang.Get(r, "Use at most 254 characters.")),
			rule.When(!r.IsPrecognitive(), rule.Message(model.Unique[models.Customer](), registrationEmailTaken(r))),
		),
		rule.Field(&f.CustomerType, rule.In(models.PrivateCustomer, models.BusinessCustomer).Message(lang.Get(r, "Select Individual or Business."))),
		rule.Field(&f.Password,
			rule.Required.Message(lang.Get(r, "Enter your password.")),
			rule.Min(12).Message(lang.Get(r, "Use at least 12 characters.")),
			rule.Message(hash.Password, lang.Get(r, "The password cannot exceed :max bytes.")),
			rule.When(!r.IsPrecognitive() || f.PasswordConfirmation != "",
				rule.Confirmed.Message(lang.Get(r, "The passwords do not match."))),
		),
	), nil
}

func registrationEmailTaken(r *web.Request) string {
	return lang.Get(r, "An account with this email address already exists.")
}

func Create(r *web.Request) *web.Response {
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := customerregistration.LoadSettings(r)
	if err != nil {
		return web.Fail(err)
	}
	fields := customerfields.Fields(customerfields.Account)
	values := make(map[string]string, len(fields))
	for _, field := range fields {
		values[field.Name] = authforms.OldText(r, field.Name)
	}
	kind := registrationKind(models.CustomerType(authforms.OldText(r, "customer_type")))
	return authforms.Page(r, "Shop/Auth/Register", inertia.Props{
		"fields": fields, "choices": policy.Choices(customerfields.Account),
		"registrationMode": settings.Mode, "initialType": kind, "initialValues": values,
	})
}

func RefreshFields(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		ProfileFields
		Email string `json:"email"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	old := map[string]any{"customer_type": registrationKind(input.CustomerType)}
	for field, value := range input.profileValues(input.Email) {
		old[field] = value
	}
	r.Session().FlashInput(old)
	return shoplocale.Redirect(r, "register").WithStatus(http.StatusSeeOther)
}

func registrationKind(kind models.CustomerType) models.CustomerType {
	if kind == models.BusinessCustomer {
		return kind
	}
	return models.PrivateCustomer
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Registration]()
	if err != nil {
		return web.Fail(err)
	}
	kind := registrationKind(form.CustomerType)
	policy, err := customerfields.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	values, invalid := policy.Values(customerfields.Account, kind, form.profileValues(form.Email))
	if len(invalid) != 0 {
		return web.InvalidErrors(invalid)
	}
	password, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	customer := models.Customer{CustomerType: kind, Email: form.Email, Password: password}
	customer.FirstName, _ = values["first_name"].(string)
	customer.LastName, _ = values["last_name"].(string)
	if phone, _ := values["account_phone"].(string); phone != "" {
		customer.Phone = &phone
	}
	mode, err := customerregistration.Register(r, &customer)
	if err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("email", registrationEmailTaken(r))
		}
		if errors.Is(err, customerregistration.ErrConfirmationUnavailable) {
			r.Report(err)
			return web.Invalid("registration", lang.Get(r, "Email registration is temporarily unavailable. Try again later."))
		}
		return web.Fail(err)
	}
	if mode == customerregistration.Confirmation {
		return shoplocale.Redirect(r, "registration.confirmation").With("status", lang.Get(r, "Open the link we sent you to activate your account."))
	}
	if err := customerrecords.Login(r, &customer); err != nil {
		return web.Fail(err)
	}
	if mode == customerregistration.Immediate {
		return customerrecords.RedirectAfterAccountAccess(r)
	}

	response := shoplocale.Redirect(r, "verification.notice")
	if err := verification.SendLink(r, &customer); err != nil {
		r.Report(err)
		return response.With("status", lang.Get(r, "Your account was created. You can request another verification link from this page."))
	}
	return response.With("status", lang.Get(r, "We sent you a link to verify your email address."))
}
