package passwordresets

import (
	"errors"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func CreateAssisted(r *web.Request) *web.Response {
	return authforms.Page(r, "Shop/Auth/AssistedReset", inertia.Props{"codeLength": customerrecords.RecoveryCodeLength})
}

func StoreAssisted(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.CustomerRecoveryPassword]()
	if err != nil {
		return web.Fail(err)
	}
	err = customerrecords.ConsumeRecoveryCode(r, form.Token, form.Password)
	if errors.Is(err, customerrecords.ErrRecoveryExpired) {
		return web.Invalid("token", shoplocale.Text(r,
			"Il codice di recupero non è valido o è scaduto.", "The recovery code is invalid or has expired."))
	}
	if err != nil {
		return web.Fail(err)
	}
	r.Session().Regenerate()
	inertia.ClearHistory(r)
	return shoplocale.Redirect(r, "login").WithStatus(http.StatusSeeOther).With("status", shoplocale.Text(r,
		"Password aggiornata. Accedi con la nuova password.", "Your password has been updated. Sign in with your new password."))
}
