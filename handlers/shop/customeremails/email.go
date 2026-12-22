package customeremails

import (
	"errors"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/handlers/shop/verification"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	return authforms.Page(r, "Shop/Customer/Email", inertia.Props{
		"email": customer.Email, "oldEmail": authforms.OldText(r, "email"), "revision": customer.Revision,
	})
}

func Store(r *web.Request) *web.Response {
	var form struct {
		Email           string `json:"email" transform:"lowercase"`
		CurrentPassword string `json:"current_password"`
		Revision        *int64 `json:"revision"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Email,
			rule.Required.Message(lang.Get(r, "Enter your new email address.")),
			rule.Email.Message(lang.Get(r, "Enter a valid email address.")),
			rule.Max(254),
		),
		rule.Field(&form.CurrentPassword,
			rule.Required.Message(lang.Get(r, "Enter your current password.")),
			rule.Max(1024),
			auth.CurrentPassword.Message(lang.Get(r, "Your current password is incorrect.")),
		),
		rule.Field(&form.Revision, rule.Required, rule.Min(0)),
	); err != nil {
		return web.Fail(err)
	}

	customer := *models.CurrentCustomer(r)
	stale := lang.Get(r, "Your account details have changed. Reload the page and try again.")
	if *form.Revision != customer.Revision {
		return web.Invalid("revision", stale)
	}
	if customer.Email == form.Email {
		if !customer.CanUseAccount() {
			return shoplocale.Redirect(r, "verification.notice")
		}
		return shoplocale.Redirect(r, "dashboard")
	}
	err := customerrecords.ChangeEmail(r, &customer, form.Email)
	switch {
	case errors.Is(err, models.ErrCustomerAccessChanged):
		return web.Invalid("revision", stale)
	case db.IsUniqueViolation(err):
		return web.Invalid("email", lang.Get(r, "An account already uses this email address."))
	case err != nil:
		return web.Fail(err)
	}
	r.Session().DestroyOtherSessions(strconv.FormatInt(customer.ID, 10))
	if err := verification.SendLink(r, &customer); err != nil {
		r.Report(err)
		return customerrecords.Logout(r).With("status", lang.Get(r, "Email address updated. Sign in with the new address to request a verification link."))
	}
	return customerrecords.Logout(r).With("status", lang.Get(r, "Email address updated. Sign in with the new address and use the link we sent to verify it."))
}
