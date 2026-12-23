package artworksettings

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/operationlog"
)

type Input struct {
	MockupEnabled *bool   `json:"mockup_enabled"`
	Required      *bool   `json:"artwork_required"`
	Layout        *string `json:"quantity_layout"`
}

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[Input]()
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite); err != nil {
			return err
		}
		return Save(ctx, input)
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/admin/settings?section=storefront").With("settings_notice", lang.Get(r, "Configurator preferences saved."))
}

func Save(ctx context.Context, input Input) error {
	values := db.Values{}
	if input.Layout != nil {
		if *input.Layout != "swatches" && *input.Layout != "table" {
			return catalog.Invalid("quantity_layout", lang.Get(ctx, "Choose a valid layout for quantities."))
		}
		values["quantity_layout"] = *input.Layout
	}
	if input.MockupEnabled != nil {
		values["mockup_enabled"] = *input.MockupEnabled
	}
	if input.Required != nil {
		values["artwork_required"] = *input.Required
	}
	if len(values) == 0 {
		return catalog.Invalid("artwork_required", lang.Get(ctx, "Choose whether to request the graphic file."))
	}
	_, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, values)
	return err
}
