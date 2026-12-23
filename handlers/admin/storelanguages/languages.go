package storelanguages

import (
	"context"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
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
	inertia.Flash(r, "toast", lang.Get(r, "Storefront languages saved."))
	return web.RedirectRoute("settings.storefront")
}

func Save(ctx context.Context, input Input) error {
	current, err := shoplocale.Load(ctx)
	if err != nil {
		return err
	}
	for _, code := range input.Ordered() {
		if !current.Selectable(code) && (!current.Enabled(code) || input.Primary == code && current.Primary != code) {
			return catalog.Invalid("primary", lang.Get(ctx, "Language unavailable."))
		}
	}
	if input.Order != "" {
		seen := map[string]bool{}
		for _, code := range strings.Split(input.Order, ",") {
			if !shoplocale.Known(code) || seen[code] {
				return catalog.Invalid("primary", lang.Get(ctx, "Choose one of the enabled languages as the primary language."))
			}
			seen[code] = true
		}
	}
	if len(input.Ordered()) == 0 {
		return catalog.Invalid("primary", lang.Get(ctx, "Enable at least one language."))
	}
	if !input.Enabled(input.Primary) {
		return catalog.Invalid("primary", lang.Get(ctx, "Choose one of the enabled languages as the primary language."))
	}
	if input.Revision == nil || *input.Revision < 0 {
		return catalog.Invalid("revision", lang.Get(ctx, "Reload the language settings."))
	}
	count, err := storecontent.IdentityTable.WhereEq("id", 1).WhereEq("locale_revision", *input.Revision).Update(ctx,
		storecontent.LanguageChanges(input.Languages, *input.Revision+1))
	if err == nil && count == 0 {
		return catalog.Invalid("revision", lang.Get(ctx, "Storefront languages have changed. Reload the page."))
	}
	return err
}
