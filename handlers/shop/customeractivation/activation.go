package customeractivation

import (
	"errors"

	"go.laravel.com/inertia"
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
		return web.Invalid("token", shoplocale.Text(r, "Il link di attivazione è scaduto o non è più valido.", "The activation link has expired or is no longer valid."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.ClearHistory(r)
	return shoplocale.Redirect(r, "login").With("status", shoplocale.Text(r, "Account attivato. Ora puoi accedere.", "Your account is active. You can now sign in."))
}

type resendInput struct {
	Email string `json:"email" transform:"lowercase"`
}

func (input *resendInput) Rules() validation.Rules {
	return validation.For(input, rule.Field(&input.Email, rule.Required.Message("Inserisci l’indirizzo email."),
		rule.Email.Message("Inserisci un indirizzo email valido."), rule.Max(254)))
}

func Resend(r *web.Request) *web.Response {
	input, err := r.Validate[resendInput]()
	if err != nil {
		return web.Fail(err)
	}
	if err := customerregistration.Resend(r, input.Email); err != nil {
		if errors.Is(err, customerregistration.ErrConfirmationUnavailable) {
			return web.Invalid("email", shoplocale.Text(r, "L’invio della conferma è temporaneamente indisponibile. Riprova più tardi.", "Confirmation emails are temporarily unavailable. Try again later."))
		}
		return web.Fail(err)
	}
	return shoplocale.Redirect(r, "registration.confirmation").
		With("status", shoplocale.Text(r, "Se c’è una registrazione in attesa, riceverai un nuovo link quando sarà possibile inviarlo.", "If you have a pending registration, you’ll receive a new link when we can send it."))
}
