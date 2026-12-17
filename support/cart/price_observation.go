package cart

import (
	"context"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/fiscal"
)

type priceObservation struct {
	UnitCents   int64  `json:"unit_cents"`
	BasisPoints int64  `json:"basis_points"`
	PriceMode   string `json:"price_mode"`
	Currency    string `json:"currency"`
}

func (m Merchandise) ItemValues(ctx context.Context, quantity int, country string) (db.Values, error) {
	if issue := m.CheckQuantity(ctx, quantity); issue != "" {
		return nil, catalog.Invalid("quantity", issue)
	}
	tariff, err := fiscal.Resolve(ctx, m.TaxClassID, country)
	if err != nil {
		return nil, err
	}
	return m.itemValues(quantity, tariff), nil
}

func (m Merchandise) itemValues(quantity int, tariff fiscal.Tariff) db.Values {
	return db.Values{
		"quantity": quantity, "name": m.Name, "code": m.Code, "price_observation": db.NewJSON(m.observePrice(tariff)),
	}
}

func (m Merchandise) observePrice(t fiscal.Tariff) priceObservation {
	return priceObservation{UnitCents: m.Promotion.Price(m.UnitCents, m.VariantID), BasisPoints: t.BasisPoints, PriceMode: t.PriceMode, Currency: t.Currency}
}
