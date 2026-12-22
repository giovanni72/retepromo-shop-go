package customeractivation

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/support/customerregistration"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Shop/Auth/ActivationNotice", inertia.Props{"oldEmail": authforms.OldText(r, "email")})
}

func Show(r *web.Request) *web.Response {
	token := r.PathValue("token")
	valid, err := customerregistration.ValidConfirmation(r, token)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"valid": valid}
	if valid {
		props["token"] = token
	}
	return authforms.Page(r, "Shop/Auth/Activate", props)
}

func Store(r *web.Request) *web.Response {
	var input struct {
		Token string `json:"token"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	err := customerregistration.Confirm(r, input.Token)
	if errors.Is(err, customerregistration.ErrInvalidConfirmation) {
		return web.Invalid("token", lang.Get(r, "The activation link has expired or is no longer valid."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	return shoplocale.Redirect(r, "login").With("status", lang.Get(r, "Your account is active. You can now sign in."))
}

type resendInput struct {
	Email string `json:"email" transform:"lowercase"`
}

func (input *resendInput) Rules() validation.Rules {
	return validation.For(input, rule.Field(&input.Email, rule.Required.Message("Enter your email address."),
		rule.Email.Message("Enter a valid email address."), rule.Max(254)))
}

func Resend(r *web.Request) *web.Response {
	input, err := r.Validate[resendInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := customerregistration.Resend(r, input.Email); err != nil {
		if errors.Is(err, customerregistration.ErrConfirmationUnavailable) {
			return web.Invalid("email", lang.Get(r, "Confirmation emails are temporarily unavailable. Try again later."))
		}
		return web.Fail(err)
	}
	return shoplocale.Redirect(r, "registration.confirmation").
		With("status", lang.Get(r, "If you have a pending registration, you’ll receive a new link when we can send it."))
}
