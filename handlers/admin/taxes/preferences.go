package taxes

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/customerfields"
	"app/support/fiscal"
)

func Preferences(r *web.Request) *web.Response {
	return renderPreferences(r, nil, nil)
}

func savedPreferences(r *web.Request, dedicated bool, draft any, err error) *web.Response {
	if !dedicated {
		return savedFiscal(r, err)
	}
	if invalid, ok := errors.AsType[*web.InputError](err); ok {
		return renderPreferences(r, draft, invalid.Fields)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(SettingsPath).With("fiscal_notice", lang.Get(r, "Saved tax configuration."))
}

func renderPreferences(r *web.Request, draft any, issues validation.Errors) *web.Response {
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return nil, err
		}
		classes, err := activeClasses(ctx)
		if err != nil {
			return nil, err
		}
		currencyLocked, err := fiscal.CurrencyLocked(ctx)
		if err != nil {
			return nil, err
		}
		priceModeLocked, err := fiscal.PriceModeLocked(ctx)
		if err != nil {
			return nil, err
		}
		return inertia.Props{
			"settings": settings, "classes": classes, "countries": customerfields.Countries(),
			"currencies": fiscal.Currencies(), "currencyLocked": currencyLocked, "priceModeLocked": priceModeLocked,
		}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	switch input := draft.(type) {
	case PreferencesInput:
		props["settingsDraft"] = input
	case chargeClassesInput:
		props["chargeDraft"] = input
	}
	props["notice"] = r.Session().Get("fiscal_notice")
	props["canWrite"], props["csrfToken"] = adminaccess.Current(r).Has(adminaccess.TaxesWrite), r.Session().Token()
	if len(issues) != 0 {
		props["issues"] = issues
		return inertia.Render("Admin/Taxes/Preferences", props).WithStatus(http.StatusUnprocessableEntity)
	}
	return inertia.Render("Admin/Taxes/Preferences", props)
}

func activeClasses(ctx context.Context) ([]class, error) {
	return fiscal.Classes.WhereEq("active", true).OrderByRaw("lower(name)").OrderBy("id").Get[class](ctx)
}
