package accesslanguage

import (
	"go.laravel.com/auth"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

func Store(r *web.Request) *web.Response {
	var form struct {
		Locale string `json:"locale"`
		Target string `json:"target"`
		Email  string `json:"email" transform:"lowercase"`
		Token  string `json:"token"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Locale, rule.Required, rule.In("it", "en")),
		rule.Field(&form.Target, rule.Required, rule.In("login", "forgot", "reset", "setup", "assisted")),
	); err != nil {
		return web.Fail(err)
	}
	var redirect *web.Response
	switch form.Target {
	case "setup":
		redirect = web.RedirectRoute("setup")
	case "reset":
		user, err := auth.ValidateResetToken[models.User](r, form.Email, form.Token)
		if err != nil {
			return web.Fail(err)
		}
		if user != nil {
			redirect = web.RedirectRoute("password.reset", "token", form.Token, "email", user.Email)
		} else {
			redirect = web.RedirectRoute("password.request")
		}
	case "assisted":
		redirect = web.RedirectRoute("password.assisted")
	case "forgot":
		redirect = web.RedirectRoute("password.request")
	default:
		redirect = web.RedirectRoute("login")
	}
	return redirect.WithCookie(adminaccess.LocaleCookie(form.Locale))
}
