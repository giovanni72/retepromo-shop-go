package offerpricing

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"app/support/tenancy"
)

var prices = db.Table("shop_selling_prices")

type Key struct {
	ProductID int64 `json:"product_id"`
	VariantID int64 `json:"variant_id"`
}

type Schedules map[Key][]Tier

func Managed(ctx context.Context) bool {
	t, ok := tenancy.Current(ctx)
	return ok && t.ID != "single"
}

// Load only approved retail amounts. An editor changing the base amount
// invalidates the previously generated quantity breaks.
func Load(ctx context.Context, ids []int64) (Schedules, error) {
	if !Managed(ctx) || len(ids) == 0 {
		return nil, nil
	}
	rows, err := prices.WhereIn("product_id", ids).Select("product_id", "variant_id", "tiers").Get[struct {
		ProductID, VariantID int64
		Tiers                db.JSON[[]Tier]
	}](ctx)
	if err != nil {
		return nil, err
	}
	out := Schedules{}
	for _, row := range rows {
		if len(row.Tiers.V) > 0 {
			out[Key{row.ProductID, row.VariantID}] = row.Tiers.V
		}
	}
	return out, nil
}
func (s Schedules) Price(product, variant, quantity, base int64) int64 {
	tiers := s[Key{product, variant}]
	if len(tiers) == 0 || tiers[0].Cents != base {
		return base
	}
	return Unit(tiers, quantity, base)
}
func (s Schedules) Breaks(product int64) []int64 {
	var out []int64
	for key, tiers := range s {
		if key.ProductID != product {
			continue
		}
		for _, tier := range tiers {
			if tier.Minimum > 1 {
				out = append(out, tier.Minimum)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
