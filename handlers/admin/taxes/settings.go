package taxes

import (
	"context"

	"go.laravel.com/db"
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
		return catalog.Invalid("country", "Scegli un paese esistente.")
	}
	if input.PriceMode != fiscal.Inclusive && input.PriceMode != fiscal.Exclusive {
		return catalog.Invalid("price_mode", "Scegli come sono espressi i prezzi.")
	}
	if input.PriceDisplay == "" {
		input.PriceDisplay = current.PriceDisplay
	}
	if input.PriceDisplay != fiscal.Inclusive && input.PriceDisplay != fiscal.Exclusive && input.PriceDisplay != "both" {
		return catalog.Invalid("price_display", "Scegli come mostrare i prezzi nel negozio.")
	}
	if input.Currency != "" && !fiscal.ValidCurrency(input.Currency) {
		return catalog.Invalid("currency", "Scegli una valuta disponibile.")
	}
	if err := current.CheckCurrency(input.ExpectedCurrency); err != nil {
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
			return catalog.Invalid("currency", "La valuta è vincolata da prodotti, ordini o importi già salvati.")
		}
	}
	if current.PriceMode != input.PriceMode {
		locked, err := fiscal.PriceModeLocked(ctx)
		if err != nil {
			return err
		}
		if locked {
			return catalog.Invalid("price_mode", "Il cambio di modalità richiede una conversione dei prezzi di catalogo o di stampa già salvati.")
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
		return web.Invalid("country", "Scegli un paese esistente.")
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
