package passwordresets

import (
	"errors"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type NewPassword struct {
	Email    string `json:"email" transform:"lowercase"`
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *NewPassword) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message("Il link di recupero non è valido."),
			rule.Email.Message("Il link di recupero non è valido."),
		),
		rule.Field(&f.Token, rule.Required.Message("Il link di recupero non è valido.")),
		rule.Field(&f.Password,
			rule.Required.Message("Inserisci la nuova password."),
			rule.Min(12).Message("Usa almeno 12 caratteri."),
			rule.Message(hash.Password, "La password non può superare :max byte."),
			rule.Confirmed.Message("Le password non coincidono."),
		),
	)
}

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
		inertia.EncryptHistory(r)
	}

	return inertia.Render("Admin/ResetPassword", props).
		WithHeader("Cache-Control", "no-store").WithHeader("Referrer-Policy", "same-origin")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NewPassword]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := auth.ResetPassword[models.User](r, form.Email, form.Token, form.Password); err != nil {
		if _, invalid := errors.AsType[*web.InputError](err); invalid {
			return web.Invalid("token", "Il link è scaduto o è già stato usato. Richiedine uno nuovo.")
		}
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	return web.RedirectRoute("login").With("status", "Password aggiornata. Accedi con la nuova password.")
}
