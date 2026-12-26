package cart

import (
	"context"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
)

type priceObservation struct {
	Tiers       []customergroups.Tier `json:"tiers"`
	BaseCents   *int64                `json:"base_cents,omitempty"`
	Stack       bool                  `json:"stack"`
	UnitCents   int64                 `json:"unit_cents"`
	BasisPoints int64                 `json:"basis_points"`
	PriceMode   string                `json:"price_mode"`
	Currency    string                `json:"currency"`
}

func (m Merchandise) ItemValues(ctx context.Context, quantity int, country string, customerID *int64) (db.Values, error) {
	if issue := m.CheckQuantity(ctx, quantity); issue != "" {
		return nil, catalog.Invalid("quantity", issue)
	}
	tariff, err := fiscal.Resolve(ctx, m.TaxClassID, country)
	if err != nil {
		return nil, err
	}
	group, err := customergroups.Schedule(ctx, customerID)
	if err != nil {
		return nil, err
	}
	return m.itemValues(quantity, tariff, group), nil
}

func (m Merchandise) itemValues(quantity int, tariff fiscal.Tariff, group customergroups.Group) db.Values {
	return db.Values{
		"quantity": quantity, "name": m.Name, "code": m.Code, "price_observation": db.NewJSON(m.observePrice(tariff, group)),
	}
}

func (m Merchandise) observePrice(t fiscal.Tariff, group customergroups.Group) priceObservation {
	return priceObservation{Tiers: group.Tiers, BaseCents: new(m.UnitCents), Stack: m.Promotion.PromotionStack,
		UnitCents: m.Promotion.Price(m.UnitCents, m.VariantID), BasisPoints: t.BasisPoints, PriceMode: t.PriceMode, Currency: t.Currency}
}

// Compare both schedules at today's combined quantity. Adding another colour
// may cross a threshold without any change to the agreed pricing rules.
func (old priceObservation) changed(m Merchandise, t fiscal.Tariff, quantity, unit int64) bool {
	if old.UnitCents != m.Promotion.Price(m.UnitCents, m.VariantID) || old.BasisPoints != t.BasisPoints || old.PriceMode != t.PriceMode || old.Currency != t.Currency {
		return true
	}
	previous := customergroups.Group{Tiers: old.Tiers}
	base, promo := m.UnitCents, m.Promotion
	if old.BaseCents != nil {
		base = *old.BaseCents
		promo = catalog.Promotion{PromotionMode: "fixed", PromotionValue: old.UnitCents, PromotionStack: old.Stack}
	}
	then, ok := promo.Unit(base, m.VariantID, previous.TierFor(quantity))
	return !ok || then != unit
}
