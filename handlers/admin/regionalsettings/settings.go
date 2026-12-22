package regionalsettings

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/operationlog"
	"app/support/regional"
)

func Edit(r *web.Request) *web.Response {
	settings, err := regional.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	zones, err := regional.TimeZones(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Settings/Regional", inertia.Props{"settings": settings, "timeZones": zones, "now": date.Now(r).UTC()})
}

type Input struct {
	TimeZone   string `json:"time_zone"`
	DateFormat string `json:"date_format"`
	Revision   *int64 `json:"revision"`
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
		// Changing the day boundary can change coupon eligibility during checkout.
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		return Save(ctx, input)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Up-to-date store date and time."))
	return web.RedirectRoute("settings.regional")
}

func Save(ctx context.Context, input Input) error {
	validZone, err := regional.ValidTimeZone(ctx, input.TimeZone)
	if err != nil {
		return err
	}
	var invalid validation.Errors
	if !validZone {
		invalid.Add("time_zone", lang.Get(ctx, "Choose a time zone available."))
	}
	if !regional.ValidDateFormat(input.DateFormat) {
		invalid.Add("date_format", lang.Get(ctx, "Choose a date format available."))
	}
	if input.Revision == nil || *input.Revision < 0 {
		invalid.Add("revision", lang.Get(ctx, "Reload the settings and try again."))
	}
	if len(invalid) != 0 {
		return &web.InputError{Fields: invalid}
	}
	count, err := regional.SettingsTable.WhereEq("id", 1).WhereEq("revision", *input.Revision).Update(ctx, db.Values{
		"time_zone": input.TimeZone, "date_format": input.DateFormat, "revision": *input.Revision + 1,
	})
	if err == nil && count == 0 {
		return catalog.Invalid("revision", lang.Get(ctx, "The settings have changed. Reload and try again."))
	}
	return err
}
