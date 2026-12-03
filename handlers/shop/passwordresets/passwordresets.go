package passwordresets

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
)

func Create(r *web.Request) *web.Response {
	token := r.PathValue("token")
	email := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("email")))
	user, err := auth.ValidateResetToken[models.Customer](r, email, token)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{}
	if user != nil {
		props["email"] = user.Email
		props["token"] = token
		inertia.EncryptHistory(r)
	}

	return inertia.Render("Shop/Auth/ResetPassword", props).
		WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "same-origin")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.NewPassword]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := auth.ResetPassword[models.Customer](r, form.Email, form.Token, form.Password); err != nil {
		if _, invalid := errors.AsType[*web.InputError](err); invalid {
			return web.Invalid("token", "Il link è scaduto o è già stato usato. Richiedine uno nuovo.")
		}
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	return web.RedirectRoute("login").With("status", "Password aggiornata. Accedi con la nuova password.")
}
