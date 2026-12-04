package taxes

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
)

func Preview(r *web.Request) *web.Response {
	var input quoteInput
	if err := r.QueryInto(&input); err != nil {
		return web.Fail(err)
	}
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return nil, err
		}
		classes, err := activeClasses(ctx)
		if err != nil {
			return nil, err
		}
		props := inertia.Props{
			"settings": settings, "classes": classes, "countries": customerfields.Countries(),
			"maxQuantity": catalog.MaxQuantity,
		}
		if err := addQuote(ctx, props, input); err != nil {
			return nil, err
		}
		if err := chargePreview(r.WithContext(ctx), props); err != nil {
			return nil, err
		}
		return props, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Taxes/Preview", props)
}
