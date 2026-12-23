package accountlocales

import (
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/shoplocale"
)

func Update(r *web.Request) *web.Response {
	var form struct {
		Locale string `json:"locale"`
	}
	languages, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	codes := shoplocale.Codes()
	for code := range languages.AdminNames() {
		codes = append(codes, code)
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.Locale, rule.Required, rule.In(codes...)),
	); err != nil {
		return web.Fail(err)
	}
	if err := adminaccess.UpdateLocale(r, models.CurrentUser(r), form.Locale); err != nil {
		return web.Fail(err)
	}
	message := lang.Get(shoplocale.Recorded(r, languages, form.Locale), "Language updated.")
	inertia.Flash(r, "toast", message)
	return web.RedirectRoute("account").WithCookie(adminaccess.LocaleCookie(form.Locale))
}
