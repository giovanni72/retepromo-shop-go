package customerpasswords

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/lang"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/support/customerrecords"
)

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Shop/Customer/Password", nil)
}

func Store(r *web.Request) *web.Response {
	var form struct {
		CurrentPassword string `json:"current_password"`
		Password        string `json:"password"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.CurrentPassword,
			rule.Required.Message(lang.Get(r, "Enter your current password.")),
			rule.Max(1024),
			auth.CurrentPassword.Message(lang.Get(r, "Your current password is incorrect.")),
		),
		rule.Field(&form.Password,
			rule.Required.Message(lang.Get(r, "Enter your new password.")),
			rule.Min(12).Message(lang.Get(r, "Use at least 12 characters.")),
			rule.Message(hash.Password, lang.Get(r, "The password must be at most :max bytes.")),
			rule.Confirmed.Message(lang.Get(r, "The passwords do not match.")),
		),
	); err != nil {
		return web.Fail(err)
	}
	if err := auth.UpdatePassword(r, form.Password); err != nil {
		if errors.Is(err, models.ErrCustomerAccessChanged) {
			return customerrecords.Logout(r).With("status", lang.Get(r, "Your session has changed. Sign in again."))
		}
		return web.Fail(err)
	}
	return customerrecords.Logout(r).With("status", lang.Get(r, "Password updated. Sign in with your new password."))
}
