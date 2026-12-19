package feature_test

import (
	"context"

	"go.laravel.com/db"

	protocol "app/internal/configprotocol"
	"app/support/catalog"
)

// Keep the pre-extraction SQL as a read-only oracle, outside the shop binary.
type reference struct{}

func (reference) Offers(ctx context.Context, productID int64, quantity int) ([]protocol.Offer, error) {
	if quantity < 1 || quantity > catalog.MaxQuantity {
		return nil, catalog.Invalid("quantity", "Quantità non valida.")
	}
	rows, err := db.Select[struct {
		protocol.Offer
		FirstSetup int64
	}](ctx, `
        WITH active_tiers AS (SELECT id, minimum FROM print_tiers WHERE active),
        current_tier AS (SELECT * FROM active_tiers WHERE minimum <= ? ORDER BY minimum DESC LIMIT 1)
        SELECT b.id, t.id AS type_id, t.name AS technique, p.id AS position_id, p.name AS position,
            p.image AS position_image, p.code AS position_code, p.allows_upload, tier.minimum AS tier_minimum, price.unit_cents,
            price.setup_cents, first_price.setup_cents AS first_setup, b.guaranteed_quantity, b.guaranteed_cents, CASE WHEN t.supports_format THEN p.a3_percent_bp END AS a3_percent_bp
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
        ORDER BY p.sort_order, p.id, t.sort_order, t.id`, quantity, productID, quantity)
	if err != nil {
		return nil, err
	}
	offers := make([]protocol.Offer, len(rows))
	for i, row := range rows {
		offers[i] = row.Offer
		o := &offers[i]
		o.PrintCents = o.UnitCents * int64(quantity)
		if quantity < o.GuaranteedQuantity && o.GuaranteedCents > o.PrintCents && o.GuaranteedCents+row.FirstSetup > o.PrintCents+o.SetupCents {
			o.SetupCents = row.FirstSetup
			o.GuaranteedApplied = true
			o.PrintCents = o.GuaranteedCents
		}
		o.TotalCents = o.PrintCents + o.SetupCents
		if o.A3PercentBP != nil {
			increment := (o.TotalCents*(*o.A3PercentBP) + 5000) / 10000
			o.A3TotalCents = new(o.TotalCents + increment)
		}
	}
	return offers, nil
}

// Minimum returns nil for products without an active print code.
func (reference) Minimum(ctx context.Context, productID int64) (*int, error) {
	return db.Table("product_print_codes AS a").Join("print_codes AS c", "c.id", "=", "a.code_id").
		WhereEq("a.product_id", productID).WhereEq("c.active", true).
		WhereRaw("EXISTS (SELECT 1 FROM catalog_product_options WHERE product_id=a.product_id)").SelectRaw("min(a.minimum)").First[*int](ctx)
}
