package storelanguages

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type Input struct {
	shoplocale.Languages
	Revision *int64 `json:"revision"`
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
	inertia.Flash(r, "toast", "Lingue della vetrina salvate.")
	return web.RedirectRoute("settings.storefront")
}

func Save(ctx context.Context, input Input) error {
	if !input.Italian && !input.English {
		return catalog.Invalid("primary", "Abilita almeno una lingua.")
	}
	if !input.Enabled(input.Primary) {
		return catalog.Invalid("primary", "Scegli una lingua principale tra quelle abilitate.")
	}
	if input.Revision == nil || *input.Revision < 0 {
		return catalog.Invalid("revision", "Ricarica la configurazione delle lingue.")
	}
	count, err := storecontent.IdentityTable.WhereEq("id", 1).WhereEq("locale_revision", *input.Revision).Update(ctx,
		storecontent.LanguageChanges(input.Languages, *input.Revision+1))
	if err == nil && count == 0 {
		return catalog.Invalid("revision", "Le lingue della vetrina sono cambiate. Ricarica la pagina.")
	}
	return err
}
