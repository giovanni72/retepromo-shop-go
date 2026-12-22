package accountpasswords

import (
	"go.laravel.com/hash"
	"go.laravel.com/lang"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

func Update(r *web.Request) *web.Response {
	var form struct {
		CurrentPassword string `json:"current_password"`
		Password        string `json:"password"`
	}
	if err := r.ValidateIntoBag("accountPassword", &form,
		rule.Field(&form.CurrentPassword, rule.Required.Message(lang.Get(r, "Enter your current password.")), rule.Max(1024)),
		rule.Field(&form.Password,
			rule.Required.Message(lang.Get(r, "Enter your new password.")),
			rule.Min(12).Message(lang.Get(r, "Use at least 12 characters.")),
			rule.Message(hash.Password, lang.Get(r, "The password must be at most :max bytes.")),
			rule.Confirmed.Message(lang.Get(r, "The passwords do not match.")),
		),
	); err != nil {
		return web.Fail(err)
	}
	if err := adminaccess.ChangePassword(r, models.CurrentUser(r), form.CurrentPassword, form.Password); err != nil {
		return web.Fail(err)
	}
	return adminaccess.SignOut(r, lang.Get(r, "Password updated. Sign in with your new password."))
}
