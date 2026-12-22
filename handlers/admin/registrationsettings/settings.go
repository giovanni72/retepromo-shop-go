package registrationsettings

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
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
		return web.Invalid("revision", lang.Get(r, "Reload the recording settings."))
	}
	switch input.Mode {
	case customerregistration.Session, customerregistration.Immediate, customerregistration.Confirmation:
	default:
		return web.Invalid("mode", lang.Get(r, "Choose a recording mode."))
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
			return catalog.Invalid("revision", lang.Get(r, "The settings have changed. Reload and try again."))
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
		return web.Invalid("mode", lang.Get(r, "Confirmation before login requires active SMTP transport and a valid store public address."))
	}
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Up-to-date recording settings."))
	return web.RedirectRoute("settings.customer-fields")
}
