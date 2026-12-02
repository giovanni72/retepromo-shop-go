package sessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type Login struct {
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *Login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email,
			rule.Required.Message("Inserisci l’indirizzo email."),
			rule.Email.Message("Inserisci un indirizzo email valido."),
		),
		rule.Field(&f.Password, rule.Required.Message("Inserisci la password.")),
	)
}

func Create(r *web.Request) *web.Response {
	if user := models.CurrentUser(r); user != nil && user.IsAdmin {
		return web.RedirectRoute("dashboard")
	}

	return inertia.Render("Admin/Login")
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Login]()
	if err != nil {
		return web.Fail(err)
	}

	user, err := auth.Validate[models.User](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil || !user.IsAdmin {
		return web.Invalid("email", "Email o password non valide.")
	}

	if err := auth.Login(r, user, false); err != nil {
		return web.Fail(err)
	}

	return auth.RedirectIntendedRoute("dashboard")
}

func Destroy(r *web.Request) *web.Response {
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}

	inertia.ClearHistory(r)
	return web.RedirectRoute("login")
}
