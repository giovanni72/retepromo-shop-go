package catalog

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/customergroups"
)

type Promotion struct {
	ID             int64
	PromotionMode  string
	PromotionValue int64
	PromotionStack bool
	PromotionBadge bool
	MaxBadge       int64           `db:"-"`
	Cheapest       int64           `db:"-"`
	CheapestBase   int64           `db:"-"`
	Specials       map[int64]int64 `db:"-"`
}

func CurrentPromotions(ctx context.Context, query *db.Query) *db.Query {
	return query.WhereEq("promotion_enabled", true).
		WhereRaw(`to_char(timezone((SELECT time_zone FROM store_regional_settings WHERE id=1), ?::timestamptz),'YYYY-MM-DD') BETWEEN promotion_from AND COALESCE(NULLIF(promotion_to,''),'9999-12-31')`, date.Now(ctx).UTC())
}

func ActivePromotions(ctx context.Context, ids []int64) (map[int64]Promotion, error) {
	result := map[int64]Promotion{}
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := CurrentPromotions(ctx, db.Table("catalog_products").WhereIn("id", ids)).
		Select("id", "promotion_mode", "promotion_value", "promotion_stack", "promotion_badge").Get[Promotion](ctx)
	if err != nil {
		return nil, err
	}
	var targeted []int64
	for _, p := range rows {
		if p.PromotionMode == "variant" {
			targeted = append(targeted, p.ID)
			p.Specials = map[int64]int64{}
		}
		result[p.ID] = p
	}
	if len(targeted) > 0 {
		type special struct {
			ID, ProductID, SpecialCents, PriceCents int64
			Available                               bool
		}
		prices, err := db.Table("catalog_variants AS v").Join("catalog_products", "v.product_id", "=", "catalog_products.id").
			WhereIn("v.product_id", targeted).WhereEq("v.active", true).WhereNotNull("v.special_cents").WhereRaw("v.special_cents < v.price_cents").
			Select("v.id", "v.product_id", "v.special_cents", "v.price_cents").SelectRaw(VariantAvailable + " AS available").Get[special](ctx)
		if err != nil {
			return nil, err
		}
		for _, v := range prices {
			p := result[v.ProductID]
			p.Specials[v.ID] = v.SpecialCents
			if !v.Available {
				continue
			}
			p.MaxBadge = max(p.MaxBadge, p.Badge(v.PriceCents, v.SpecialCents))
			if p.Cheapest == 0 || v.SpecialCents < p.Cheapest {
				p.Cheapest = v.SpecialCents
				p.CheapestBase = v.PriceCents
			}
			result[v.ProductID] = p
		}
	}
	return result, nil
}

// A promotion never increases a price, even after a later catalog import.
func (p Promotion) Price(base, variant int64) int64 {
	switch p.PromotionMode {
	case "percent":
		discounted, _ := (customergroups.Tier{BasisPoints: p.PromotionValue}).Unit(base)
		return max(min(base, 1), discounted)
	case "fixed":
		if p.PromotionValue > 0 {
			return min(base, p.PromotionValue)
		}
	case "variant":
		if price := p.Specials[variant]; price > 0 {
			return min(base, price)
		}
	}
	return base
}

func (p Promotion) Unit(base, variant int64, tier customergroups.Tier) (int64, bool) {
	special := p.Price(base, variant)
	if p.PromotionStack || tier.BasisPoints < 0 {
		return tier.Unit(special)
	}
	unit, ok := tier.Unit(base)
	return min(special, unit), ok
}

func (p Promotion) Badge(base, special int64) int64 {
	if !p.PromotionBadge || special >= base {
		return 0
	}
	if p.PromotionMode == "percent" {
		return p.PromotionValue
	}
	return max(int64(1), (base-special)*10000/base)
}
