package accounts

import (
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

func Edit(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	return inertia.Render("Admin/Account", inertia.Props{
		"profile": map[string]string{
			"name": user.Name, "email": user.Email, "role": adminaccess.Current(r).Name,
			"avatar": adminaccess.AvatarURL(user), "locale": adminaccess.Locale(r),
		},
	})
}

func Update(r *web.Request) *web.Response {
	var form struct {
		Name            string `json:"name"`
		Email           string `json:"email" transform:"lowercase"`
		CurrentPassword string `json:"current_password"`
	}
	if err := r.ValidateIntoBag("profile", &form,
		rule.Field(&form.Name,
			rule.Required.Message(lang.Get(r, "Enter your name.")),
			rule.Max(255).Message(lang.Get(r, "Use at most 255 characters.")),
		),
		rule.Field(&form.Email, rule.Required, rule.Email, rule.Max(255)),
		rule.Field(&form.CurrentPassword, rule.Max(1024)),
	); err != nil {
		return web.Fail(err)
	}
	name := strings.TrimSpace(form.Name)
	if name == "" || strings.ContainsFunc(name, unicode.IsControl) {
		return web.Invalid("name", lang.Get(r, "Enter a valid name."))
	}
	changedEmail, err := adminaccess.UpdateProfile(r, models.CurrentUser(r), name, form.Email, form.CurrentPassword)
	if db.IsUniqueViolation(err) {
		return web.Invalid("email", lang.Get(r, "This email address is already in use."))
	}
	if err != nil {
		return web.Fail(err)
	}
	if changedEmail {
		return adminaccess.SignOut(r, lang.Get(r, "Email updated. Sign in with your new address."))
	}
	inertia.Flash(r, "toast", lang.Get(r, "Profile updated."))
	return web.RedirectRoute("account")
}
