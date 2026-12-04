package customerpasswords

import (
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Shop/Customer/Password", nil)
}

func Store(r *web.Request) *web.Response {
	var form struct {
		CurrentPassword string `json:"current_password"`
		Password        string `json:"password"`
	}
	if err := r.ValidateInto(&form,
		rule.Field(&form.CurrentPassword,
			rule.Required.Message(shoplocale.Text(r, "Inserisci la password attuale.", "Enter your current password.")),
			rule.Max(1024),
			auth.CurrentPassword.Message(shoplocale.Text(r, "La password attuale non è corretta.", "Your current password is incorrect.")),
		),
		rule.Field(&form.Password,
			rule.Required.Message(shoplocale.Text(r, "Inserisci la nuova password.", "Enter your new password.")),
			rule.Min(12).Message(shoplocale.Text(r, "Usa almeno 12 caratteri.", "Use at least 12 characters.")),
			rule.Message(hash.Password, shoplocale.Text(r, "La password non può superare :max byte.", "The password must be at most :max bytes.")),
			rule.Confirmed.Message(shoplocale.Text(r, "Le password non coincidono.", "The passwords do not match.")),
		),
	); err != nil {
		return web.Fail(err)
	}
	if err := auth.UpdatePassword(r, form.Password); err != nil {
		if errors.Is(err, models.ErrCustomerAccessChanged) {
			return customerrecords.Logout(r).With("status", shoplocale.Text(r, "La sessione è cambiata. Accedi di nuovo.", "Your session has changed. Sign in again."))
		}
		return web.Fail(err)
	}
	return customerrecords.Logout(r).With("status", shoplocale.Text(r, "Password aggiornata. Accedi con la nuova password.", "Password updated. Sign in with your new password."))
}
