package passwordresets

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	token := r.PathValue("token")
	email := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("email")))
	var user *models.Customer
	var err error
	if customerrecords.IsAssistedRecovery(token) {
		var found models.Customer
		found, err = customerrecords.RecoveryCustomer(r, token)
		if errors.Is(err, customerrecords.ErrRecoveryExpired) {
			err = nil
		} else if err == nil {
			user = &found
		}
	} else {
		var raw string
		var version int64
		raw, version, err = customerrecords.SelfReset(r, email, token)
		if err == nil {
			user, err = auth.ValidateResetToken[models.Customer](r, email, raw)
			if user != nil && user.AccessVersion != version {
				user = nil
			}
		} else if errors.Is(err, customerrecords.ErrRecoveryExpired) {
			err = nil
		}
	}
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{}
	if user != nil {
		props["email"] = user.Email
		props["token"] = token
	}

	return authforms.Page(r, "Shop/Auth/ResetPassword", props).WithHeader("Referrer-Policy", "no-referrer")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.NewPassword]()
	if err != nil {
		return web.Fail(err)
	}

	if customerrecords.IsAssistedRecovery(form.Token) {
		err = customerrecords.ConsumeRecovery(r, form.Email, form.Token, form.Password)
	} else {
		var raw string
		var version int64
		raw, version, err = customerrecords.SelfReset(r, form.Email, form.Token)
		if err == nil {
			request := r.WithContext(models.WithCustomerPasswordVersion(r.Context(), version))
			_, err = auth.ResetPassword[models.Customer](request, form.Email, raw, form.Password)
		}
	}
	if err != nil {
		if _, invalid := errors.AsType[*web.InputError](err); invalid ||
			errors.Is(err, customerrecords.ErrRecoveryExpired) || errors.Is(err, models.ErrCustomerAccessChanged) {
			return web.Invalid("token", shoplocale.Text(r, "Il link è scaduto o è già stato usato. Richiedine uno nuovo.", "This link has expired or was already used. Request a new one."))
		}
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	return shoplocale.Redirect(r, "login").With("status", shoplocale.Text(r, "Password aggiornata. Accedi con la nuova password.", "Your password has been updated. Sign in with your new password."))
}
