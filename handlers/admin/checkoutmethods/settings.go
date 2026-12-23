package checkoutmethods

import (
	"context"
	"errors"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/customerregistration"
	"app/support/fiscal"
	"app/support/operationlog"
)

func UpdateSettings(r *web.Request) *web.Response {
	var input struct {
		fiscal.RevisionInput
		GuestEnabled validation.Sometimes[bool] `json:"guest_enabled"`
		Countries    *[]string                  `json:"countries"`
		Receipt      validation.Sometimes[bool] `json:"order_receipt_enabled"`
		CancelNotice validation.Sometimes[bool] `json:"order_cancel_notice_enabled"`
		RefundNotice validation.Sometimes[bool] `json:"order_refund_notice_enabled"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.GuestEnabled.Present {
		if err := adminaccess.Require(r, adminaccess.RegistrationWrite); err != nil {
			return web.Fail(err)
		}
	}
	var countries []string
	if input.Countries != nil {
		var err error
		countries, err = validCountries(r, *input.Countries)
		if err != nil {
			return web.Fail(err)
		}
	}
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		emailSettings := input.Receipt.Present || input.CancelNotice.Present || input.RefundNotice.Present
		if emailSettings {
			if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.EmailWrite); err != nil {
				return err
			}
		}
		fiscalSettings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if input.Countries != nil || input.GuestEnabled.Present {
			if err := fiscalSettings.CheckRevision(r, input.FiscalRevision); err != nil {
				return err
			}
		}
		previous, err := checkout.LoadSettings(ctx)
		if err != nil {
			return err
		}
		values := db.Values{"guest_enabled": input.GuestEnabled, "order_receipt_enabled": input.Receipt,
			"order_cancel_notice_enabled": input.CancelNotice, "order_refund_notice_enabled": input.RefundNotice}
		if emailSettings {
			values["notification_revision"] = db.Raw("notification_revision + 1")
		}
		if _, err := checkout.SettingsTable.WhereEq("id", 1).Update(ctx, values); err != nil {
			return err
		}
		if guest, supplied := input.GuestEnabled.Get(); supplied && previous.GuestEnabled != guest {
			if _, err := customerregistration.SettingsTable.WhereEq("id", 1).
				Update(ctx, db.Values{"revision": db.Raw("revision + 1")}); err != nil {
				return err
			}
		}
		if input.Countries == nil {
			return nil
		}
		return replaceCountries(ctx, countries)
	})
	return saved(r, err)
}

const countriesPath = "/admin/settings/countries"

type CountriesInput struct {
	fiscal.RevisionInput
	Countries []string `json:"countries"`
}

func Countries(r *web.Request) *web.Response { return renderCountries(r, nil, nil) }

func SaveCountries(r *web.Request) *web.Response {
	input, err := r.Bind[CountriesInput]()
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite); err != nil {
			return err
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if err := settings.CheckRevision(r, input.FiscalRevision); err != nil {
			return err
		}
		return StoreCountries(ctx, input.Countries)
	})
	if err != nil {
		var invalid *web.InputError
		if errors.As(err, &invalid) {
			return renderCountries(r, &input.Countries, invalid.Fields)
		}
		return web.Fail(err)
	}
	return web.Redirect(countriesPath).With("checkout_notice", lang.Get(r, "Enabled countries updated."))
}

func StoreCountries(ctx context.Context, selected []string) error {
	countries, err := validCountries(ctx, selected)
	if err != nil {
		return err
	}
	return replaceCountries(ctx, countries)
}

func renderCountries(r *web.Request, pending *[]string, issues validation.Errors) *web.Response {
	props, err := db.TransactionValue(db.Writer(r), func(ctx context.Context) (inertia.Props, error) {
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return nil, err
		}
		enabled, err := checkout.AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
		if err != nil {
			return nil, err
		}
		selected := enabled
		if pending != nil {
			selected = *pending
		}
		return inertia.Props{"enabled": enabled, "selected": selected, "revision": settings.Revision}, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	props["countries"], props["csrfToken"], props["issues"] = customerfields.Countries(), r.Session().Token(), issues
	props["canWrite"], props["notice"] = adminaccess.Current(r).Has(adminaccess.SettingsWrite), r.Session().Get("checkout_notice")
	response := inertia.Render("Admin/Checkout/Countries", props)
	if len(issues) != 0 {
		return response.WithStatus(422)
	}
	return response
}

func validCountries(ctx context.Context, countries []string) ([]string, error) {
	countries = slices.Clone(countries)
	slices.Sort(countries)
	countries = slices.Compact(countries)
	for _, country := range countries {
		if !fiscal.ValidCountry(country) {
			return nil, catalog.Invalid("countries", lang.Get(ctx, "Select valid countries."))
		}
	}
	return countries, nil
}

func replaceCountries(ctx context.Context, countries []string) error {
	current, err := checkout.AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
	if err != nil || slices.Equal(current, countries) {
		return err
	}
	if _, err := checkout.AllowedCountries.WhereNotIn("country", countries).Delete(ctx); err != nil {
		return err
	}
	if len(countries) == 0 {
		return nil
	}
	rows := make([]db.Values, 0, len(countries))
	for _, country := range countries {
		rows = append(rows, db.Values{"country": country})
	}
	_, err = checkout.AllowedCountries.InsertOrIgnore(ctx, rows...)
	return err
}
