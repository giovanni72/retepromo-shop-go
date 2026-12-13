// Package customization resolves print options for a product across its variants.
package customization

import (
	"context"

	"app/support/catalog"
	"go.laravel.com/db"
)

type Offer struct {
	PositionImage      string `json:"position_image"`
	ID                 int64  `json:"combination_id"`
	TypeID             int64  `json:"type_id"`
	Technique          string `json:"technique"`
	PositionID         int64  `json:"position_id"`
	Position           string `json:"position"`
	PositionCode       string `json:"position_code"`
	AllowsUpload       bool   `json:"allows_upload"`
	TierMinimum        int    `json:"tier_minimum"`
	UnitCents          int64  `json:"tier_unit_cents"`
	SetupCents         int64  `json:"setup_cents"`
	GuaranteedQuantity int    `json:"guaranteed_quantity"`
	GuaranteedCents    int64  `json:"guaranteed_cents"`
	GuaranteedApplied  bool   `json:"guaranteed_applied" db:"-"`
	PrintCents         int64  `json:"print_cents" db:"-"`
	TotalCents         int64  `json:"total_cents" db:"-"`
	A3PercentBP        *int64 `json:"a3_percent_bp" db:"a3_percent_bp"`
	A3TotalCents       *int64 `json:"a3_total_cents" db:"-"`
}

func (embedded) Offers(ctx context.Context, productID int64, quantity int) ([]Offer, error) {
	if quantity < 1 || quantity > catalog.MaxQuantity {
		return nil, catalog.Invalid("quantity", "Quantità non valida.")
	}
	rows, err := db.Select[Offer](ctx, `
        WITH active_tiers AS (SELECT id, minimum FROM print_tiers WHERE active),
        current_tier AS (SELECT * FROM active_tiers WHERE minimum <= ? ORDER BY minimum DESC LIMIT 1)
        SELECT b.id, t.id AS type_id, t.name AS technique, p.id AS position_id, p.name AS position,
            p.image AS position_image, p.code AS position_code, p.allows_upload, tier.minimum AS tier_minimum, price.unit_cents,
            CASE WHEN ? < b.guaranteed_quantity THEN first_price.setup_cents ELSE price.setup_cents END AS setup_cents,
            b.guaranteed_quantity, b.guaranteed_cents, CASE WHEN t.supports_format THEN p.a3_percent_bp END AS a3_percent_bp
        FROM product_print_codes a JOIN print_codes c ON c.id=a.code_id AND c.active
        JOIN print_combinations b ON b.code_id=c.id AND b.active
        JOIN print_types t ON t.id=b.type_id AND t.active JOIN print_positions p ON p.id=b.position_id AND p.active
        CROSS JOIN current_tier tier JOIN print_prices price ON price.combination_id=b.id AND price.tier_id=tier.id
        JOIN print_prices first_price ON first_price.combination_id=b.id AND first_price.tier_id=(SELECT id FROM active_tiers ORDER BY minimum LIMIT 1)
        WHERE a.product_id=? AND a.minimum<=?
          AND EXISTS (SELECT 1 FROM catalog_product_options WHERE product_id=a.product_id)
          AND EXISTS (SELECT 1 FROM catalog_variants WHERE product_id=a.product_id AND active)
          AND NOT EXISTS (SELECT 1 FROM product_print_exclusions e WHERE e.product_id=a.product_id AND e.combination_id=b.id)
          AND NOT EXISTS (SELECT 1 FROM active_tiers x WHERE NOT EXISTS (
              SELECT 1 FROM print_prices y WHERE y.combination_id=b.id AND y.tier_id=x.id))
        ORDER BY p.sort_order, p.id, t.sort_order, t.id`, quantity, quantity, productID, quantity)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		o := &rows[i]
		o.PrintCents = o.UnitCents * int64(quantity)
		if quantity < o.GuaranteedQuantity {
			o.GuaranteedApplied = true
			o.PrintCents = o.GuaranteedCents
		}
		o.TotalCents = o.PrintCents + o.SetupCents
		if o.A3PercentBP != nil {
			increment := (o.TotalCents*(*o.A3PercentBP) + 5000) / 10000
			o.A3TotalCents = new(o.TotalCents + increment)
		}
	}
	if rows == nil {
		rows = []Offer{}
	}
	return rows, nil
}

// Minimum returns nil for products without an active print code.
func (embedded) Minimum(ctx context.Context, productID int64) (*int, error) {
	return db.Table("product_print_codes AS a").Join("print_codes AS c", "c.id", "=", "a.code_id").
		WhereEq("a.product_id", productID).WhereEq("c.active", true).
		WhereRaw("EXISTS (SELECT 1 FROM catalog_product_options WHERE product_id=a.product_id)").SelectRaw("min(a.minimum)").First[*int](ctx)
}
