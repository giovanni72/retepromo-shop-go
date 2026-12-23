package taxes

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/support/operationlog"
)

type class struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	RateID      int64  `json:"rate_id"`
	Active      bool   `json:"active"`
}

type destinationRule struct {
	ID      int64  `json:"id"`
	ClassID int64  `json:"class_id"`
	RateID  int64  `json:"rate_id"`
	Country string `json:"country"`
}

const basePreviewCountry = "BASE"

type quoteInput struct {
	Preview  bool   `json:"preview_product"`
	ClassID  int64  `json:"class_id"`
	Amount   string `json:"amount"`
	Quantity int    `json:"quantity"`
	Country  string `json:"country" transform:"uppercase"`
}

type quote struct {
	fiscal.Tariff
	Net   int64 `json:"net,string"`
	Tax   int64 `json:"tax,string"`
	Gross int64 `json:"gross,string"`
}

func Index(r *web.Request) *web.Response {
	var input quoteInput
	if err := r.QueryInto(&input); err != nil {
		return web.Fail(err)
	}
	var props inertia.Props
	err := db.Transaction(r, func(ctx context.Context) error {
		var err error
		props, err = configuration(ctx)
		if err != nil {
			return err
		}
		if err := addQuote(ctx, props, input); err != nil {
			return err
		}
		return chargePreview(r.WithContext(ctx), props)
	})
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Taxes/Index", props)
}

func addQuote(ctx context.Context, props inertia.Props, input quoteInput) error {
	props["quoteInput"] = input
	if input.Preview || input.ClassID != 0 {
		amount, valid := catalog.PriceCents(input.Amount)
		if input.ClassID <= 0 {
			props["quoteError"] = lang.Get(ctx, "Choose an active tax class.")
		} else if !valid || input.Quantity < 1 || input.Quantity > catalog.MaxQuantity || (input.Country != "" && input.Country != basePreviewCountry && !fiscal.ValidCountry(input.Country)) {
			props["quoteError"] = lang.Get(ctx, "Check the amount, quantity and destination.")
		} else {
			var tariff fiscal.Tariff
			var err error
			if input.Country == basePreviewCountry {
				tariff, err = fiscal.ResolveBase(ctx, input.ClassID)
			} else {
				tariff, err = fiscal.Resolve(ctx, input.ClassID, input.Country)
			}
			if errors.Is(err, sql.ErrNoRows) {
				props["quoteError"] = lang.Get(ctx, "Choose an active tax class.")
			} else if err != nil {
				return err
			} else {
				totals := tariff.Line(amount, input.Quantity)
				props["quote"] = quote{Tariff: tariff, Net: totals.Net, Tax: totals.Tax, Gross: totals.Gross}
			}
		}
	}
	return nil
}

func configuration(ctx context.Context) (inertia.Props, error) {
	view, err := readTaxCatalog(ctx)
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
	return inertia.Props{"priceModeLocked": priceModeLocked, "settings": view.settings, "rates": view.rates, "classes": view.classes,
		"rules": view.rules, "countries": view.countries, "zones": view.zones, "coverage": view.coverage,
		"currencies": fiscal.Currencies(), "currencyLocked": currencyLocked}, nil
}

type taxCatalog struct {
	settings  fiscal.Settings
	rates     []fiscal.Rate
	classes   []class
	rules     []destinationRule
	zones     []fiscal.Zone
	countries []string
	coverage  []coverageRow
}

func readTaxCatalog(ctx context.Context) (taxCatalog, error) {
	var view taxCatalog
	var err error
	view.settings, err = fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
	if err != nil {
		return view, err
	}
	view.rates, err = fiscal.Rates.OrderBy("name").Get[fiscal.Rate](ctx)
	if err != nil {
		return view, err
	}
	view.classes, err = fiscal.Classes.OrderBy("name").Get[class](ctx)
	if err != nil {
		return view, err
	}
	view.rules, err = fiscal.Rules.OrderBy("country").OrderBy("class_id").Get[destinationRule](ctx)
	if err != nil {
		return view, err
	}
	view.zones, err = fiscal.ListZones(ctx)
	if err != nil {
		return view, err
	}
	view.countries = customerfields.Countries()
	view.coverage, err = taxCoverage(ctx, view.countries, view.rates, view.classes, view.rules, view.zones)
	return view, err
}

func write(r *web.Request, revision *int64, change func(context.Context, fiscal.Settings) error) *web.Response {
	return savedFiscal(r, writeFiscal(r, revision, change))
}

func writeFiscal(r *web.Request, revision *int64, change func(context.Context, fiscal.Settings) error) error {
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.TaxesWrite); err != nil {
			return err
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if err := settings.CheckRevision(r, revision); err != nil {
			return err
		}
		return change(ctx, settings)
	})
	if db.IsUniqueViolation(err) {
		return catalog.Invalid("name", lang.Get(r, "There is already an entry with this name."))
	}
	if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" {
		return catalog.Invalid("reference", lang.Get(r, "The item is in use. Remove links first."))
	}
	return err
}

func savedFiscal(r *web.Request, err error) *web.Response {
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Saved tax configuration."))
	return web.RedirectRoute("catalog.taxes")
}

func requireActive(ctx context.Context, table *db.Query, id int64, field string) error {
	found, err := table.WhereEq("id", id).WhereEq("active", true).Exists(ctx)
	if err == nil && !found {
		return catalog.Invalid(field, lang.Get(ctx, "Select an existing active entry."))
	}
	return err
}
