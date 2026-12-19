package registrationsettings

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerregistration"
	"app/support/fiscal"
	"app/support/operationlog"
)

func Update(r *web.Request) *web.Response {
	var input struct {
		Revision *int64                    `json:"revision"`
		Mode     customerregistration.Mode `json:"mode"`
		Guest    *bool                     `json:"guest_enabled"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Revision == nil || *input.Revision < 0 {
		return web.Invalid("revision", "Ricarica le impostazioni di registrazione.")
	}
	switch input.Mode {
	case customerregistration.Session, customerregistration.Immediate, customerregistration.Confirmation:
	default:
		return web.Invalid("mode", "Scegli una modalità di registrazione.")
	}
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.RegistrationWrite); err != nil {
			return err
		}
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		settings, err := customerregistration.SettingsTable.LockForUpdate().Find[customerregistration.Settings](ctx, 1)
		if err != nil {
			return err
		}
		if settings.Revision != *input.Revision {
			return catalog.Invalid("revision", "Le impostazioni sono cambiate. Ricarica e riprova.")
		}
		if input.Mode == customerregistration.Confirmation {
			if err := customerregistration.CheckConfirmationMail(ctx); err != nil {
				return err
			}
		}
		if _, err := customerregistration.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{
			"revision": settings.Revision + 1, "mode": input.Mode,
		}); err != nil {
			return err
		}
		if input.Guest != nil {
			_, err = checkout.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"guest_enabled": *input.Guest})
		}
		return err
	})
	if errors.Is(err, customerregistration.ErrConfirmationUnavailable) {
		return web.Invalid("mode", "La conferma prima del login richiede un trasporto SMTP attivo e un indirizzo pubblico del negozio valido.")
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Impostazioni di registrazione aggiornate.")
	return web.RedirectRoute("settings.customer-fields")
}
