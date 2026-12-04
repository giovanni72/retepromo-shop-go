package accountlocales

import (
	"go.laravel.com/inertia"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

func Update(r *web.Request) *web.Response {
	var form struct {
		Locale string `json:"locale"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Locale, rule.Required, rule.In("it", "en")),
	); err != nil {
		return web.Fail(err)
	}
	if err := adminaccess.UpdateLocale(r, models.CurrentUser(r), form.Locale); err != nil {
		return web.Fail(err)
	}
	message := "Lingua aggiornata."
	if form.Locale == "en" {
		message = "Language updated."
	}
	inertia.Flash(r, "toast", message)
	return web.RedirectRoute("account").WithCookie(adminaccess.LocaleCookie(form.Locale))
}
