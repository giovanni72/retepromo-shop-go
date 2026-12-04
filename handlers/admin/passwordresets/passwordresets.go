package passwordresets

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/support/adminaccess"
)

func Create(r *web.Request) *web.Response {
	token := r.PathValue("token")
	email := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("email")))
	user, err := auth.ValidateResetToken[models.User](r, email, token)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{}
	if user != nil {
		props["email"] = user.Email
		props["token"] = token
	}

	return authforms.Page(r, "Admin/ResetPassword", props).WithHeader("Referrer-Policy", "same-origin")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.NewPassword]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password); err != nil {
		if _, invalid := errors.AsType[*web.InputError](err); invalid || errors.Is(err, models.ErrAdminCredentialsChanged) {
			return web.Invalid("token", adminaccess.Text(r, "Il link è scaduto o è già stato usato. Richiedine uno nuovo.", "This link has expired or was already used. Request a new one."))
		}
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	return web.RedirectRoute("login").With("status", adminaccess.Text(r, "Password aggiornata. Accedi con la nuova password.", "Password updated. Sign in with your new password."))
}
