package artworksettings

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/checkout"
	"app/support/operationlog"
)

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Required *bool `json:"artwork_required"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Required == nil {
		return web.Invalid("artwork_required", "Scegli se richiedere il file grafico.")
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite); err != nil {
			return err
		}
		_, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, db.Values{"artwork_required": *input.Required})
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/admin/settings?section=storefront").With("settings_notice", "Preferenza sui file grafici salvata.")
}
