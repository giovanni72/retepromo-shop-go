package accountpasswords

import (
	"go.laravel.com/hash"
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
		rule.Field(&form.CurrentPassword, rule.Required.Message(adminaccess.Text(r, "Inserisci la password attuale.", "Enter your current password.")), rule.Max(1024)),
		rule.Field(&form.Password,
			rule.Required.Message(adminaccess.Text(r, "Inserisci la nuova password.", "Enter your new password.")),
			rule.Min(12).Message(adminaccess.Text(r, "Usa almeno 12 caratteri.", "Use at least 12 characters.")),
			rule.Message(hash.Password, adminaccess.Text(r, "La password non può superare :max byte.", "The password must be at most :max bytes.")),
			rule.Confirmed.Message(adminaccess.Text(r, "Le password non coincidono.", "The passwords do not match.")),
		),
	); err != nil {
		return web.Fail(err)
	}
	if err := adminaccess.ChangePassword(r, models.CurrentUser(r), form.CurrentPassword, form.Password); err != nil {
		return web.Fail(err)
	}
	return adminaccess.SignOut(r, adminaccess.Text(r, "Password aggiornata. Accedi con la nuova password.", "Password updated. Sign in with your new password."))
}
