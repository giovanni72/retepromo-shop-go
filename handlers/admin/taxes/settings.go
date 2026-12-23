package taxes

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/fiscal"
)

type PreferencesInput struct {
	fiscal.RevisionInput
	Country          string `json:"country"`
	Currency         string `json:"currency"`
	PriceMode        string `json:"price_mode"`
	PriceDisplay     string `json:"price_display"`
	DefaultClassID   *int64 `json:"default_class_id"`
	ExpectedCurrency string `json:"expected_currency"`
}

func UpdateSettings(r *web.Request) *web.Response { return updateSettings(r, false) }

func SavePreferences(r *web.Request) *web.Response { return updateSettings(r, true) }

func updateSettings(r *web.Request, dedicated bool) *web.Response {
	var input PreferencesInput
	if err := r.BindInto(&input); err != nil {
		return savedPreferences(r, dedicated, input, err)
	}
	err := writeFiscal(r, input.FiscalRevision, func(ctx context.Context, current fiscal.Settings) error {
		return ApplyPreferences(ctx, current, input)
	})
	return savedPreferences(r, dedicated, input, err)
}

func ApplyPreferences(ctx context.Context, current fiscal.Settings, input PreferencesInput) error {
	if input.Country != "" && !fiscal.ValidCountry(input.Country) {
		return catalog.Invalid("country", lang.Get(ctx, "Choose an existing country."))
	}
	if input.PriceMode != fiscal.Inclusive && input.PriceMode != fiscal.Exclusive {
		return catalog.Invalid("price_mode", lang.Get(ctx, "Choose how prices are expressed."))
	}
	if input.PriceDisplay == "" {
		input.PriceDisplay = current.PriceDisplay
	}
	if input.PriceDisplay != fiscal.Inclusive && input.PriceDisplay != fiscal.Exclusive && input.PriceDisplay != "both" {
		return catalog.Invalid("price_display", lang.Get(ctx, "Choose how to show prices in the store."))
	}
	if input.Currency != "" && !fiscal.ValidCurrency(input.Currency) {
		return catalog.Invalid("currency", lang.Get(ctx, "Choose a currency available."))
	}
	if err := current.CheckCurrency(ctx, input.ExpectedCurrency); err != nil {
		return err
	}
	if input.Currency == "" {
		input.Currency = current.Currency
	}
	if current.Currency != input.Currency {
		locked, err := fiscal.CurrencyLocked(ctx)
		if err != nil {
			return err
		}
		if locked {
			return catalog.Invalid("currency", lang.Get(ctx, "The currency is bound by products, orders or amounts already saved."))
		}
	}
	if current.PriceMode != input.PriceMode {
		locked, err := fiscal.PriceModeLocked(ctx)
		if err != nil {
			return err
		}
		if locked {
			return catalog.Invalid("price_mode", lang.Get(ctx, "The change of mode requires a conversion of the catalog or print prices already saved."))
		}
	}
	if input.DefaultClassID != nil {
		if err := requireActive(ctx, fiscal.Classes, *input.DefaultClassID, "default_class_id"); err != nil {
			return err
		}
	}
	return update(ctx, fiscal.SettingsTable, 1, db.Values{"country": input.Country, "currency": input.Currency, "price_mode": input.PriceMode, "price_display": input.PriceDisplay, "default_class_id": input.DefaultClassID})
}

func StoreRule(r *web.Request) *web.Response {
	var input struct {
		fiscal.RevisionInput
		ClassID int64  `json:"class_id"`
		RateID  int64  `json:"rate_id"`
		Country string `json:"country"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if !fiscal.ValidCountry(input.Country) {
		return web.Invalid("country", lang.Get(r, "Choose an existing country."))
	}
	return write(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		if err := requireActive(ctx, fiscal.Classes, input.ClassID, "class_id"); err != nil {
			return err
		}
		if err := requireActive(ctx, fiscal.Rates, input.RateID, "rate_id"); err != nil {
			return err
		}
		_, err := fiscal.Rules.Upsert(ctx, []db.Values{{"class_id": input.ClassID, "country": input.Country, "rate_id": input.RateID}}, []string{"class_id", "country"}, []string{"rate_id"})
		return err
	})
}

func DestroyRule(r *web.Request) *web.Response { return destroy(r, "rule", fiscal.Rules) }
