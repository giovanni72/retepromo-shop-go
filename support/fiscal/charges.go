package fiscal

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/catalog"
)

var ErrChargeClass = errors.New("active tax class required for the charge")

type ChargeClasses struct {
	ShippingClassID *int64 `json:"shipping_class_id"`
	PaymentClassID  *int64 `json:"payment_class_id"`
}

func (c ChargeClasses) Uses(id int64) bool {
	return (c.ShippingClassID != nil && *c.ShippingClassID == id) ||
		(c.PaymentClassID != nil && *c.PaymentClassID == id)
}

type Charge struct {
	ClassID     *int64 `json:"class_id"`
	RateName    string `json:"rate_name"`
	BasisPoints int64  `json:"basis_points"`
	ZoneName    string `json:"zone_name,omitempty"`
	Totals
}

type ChargesQuote struct {
	Shipping  Charge `json:"shipping"`
	Payment   Charge `json:"payment"`
	Country   string `json:"country"`
	Currency  string `json:"currency"`
	PriceMode string `json:"price_mode"`
	Totals
}

// QuoteCharges resolves both lines under the same settings lock and rounds each independently.
func QuoteCharges(ctx context.Context, country string, shipping, payment int64) (ChargesQuote, error) {
	var quote ChargesQuote
	if country != "" && !ValidCountry(country) {
		return quote, catalog.Invalid("charge_country", lang.Get(ctx, "Choose an existing country."))
	}
	if shipping < 0 || shipping > catalog.MaxPrice || payment < 0 || payment > catalog.MaxPrice {
		return quote, catalog.Invalid("charge_amount", lang.Get(ctx, "Check the amounts."))
	}
	err := db.Transaction(ctx, func(ctx context.Context) error {
		settings, err := SettingsTable.SharedLock().Find[Settings](ctx, 1)
		if err != nil {
			return err
		}
		if country == "" {
			country = settings.Country
		}
		quote.Country, quote.PriceMode = country, settings.PriceMode
		quote.Currency = settings.Currency

		quote.Shipping, err = QuoteCharge(ctx, settings.ShippingClassID, shipping, country)
		if errors.Is(err, ErrChargeClass) {
			return catalog.Invalid("shipping", lang.Get(ctx, "Assign an active tax class to shipping."))
		}
		if err != nil {
			return err
		}
		quote.Payment, err = QuoteCharge(ctx, settings.PaymentClassID, payment, country)
		if errors.Is(err, ErrChargeClass) {
			return catalog.Invalid("payment", lang.Get(ctx, "Assign an active tax class to the fee."))
		}
		if err != nil {
			return err
		}
		quote.Totals = Totals{Net: quote.Shipping.Net + quote.Payment.Net, Tax: quote.Shipping.Tax + quote.Payment.Tax, Gross: quote.Shipping.Gross + quote.Payment.Gross}
		return nil
	})
	return quote, err
}

func QuoteCharge(ctx context.Context, id *int64, cents int64, country string) (Charge, error) {
	if id == nil {
		if cents != 0 {
			return Charge{}, ErrChargeClass
		}
		return Charge{}, nil
	}
	tariff, err := Resolve(ctx, *id, country)
	if errors.Is(err, sql.ErrNoRows) {
		return Charge{}, ErrChargeClass
	}
	if err != nil {
		return Charge{}, err
	}
	return Charge{ClassID: id, RateName: tariff.RateName, BasisPoints: tariff.BasisPoints, ZoneName: tariff.ZoneName, Totals: tariff.Line(cents, 1)}, nil
}
