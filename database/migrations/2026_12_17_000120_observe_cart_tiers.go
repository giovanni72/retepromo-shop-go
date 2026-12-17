package migrations

import (
	"context"

	"go.laravel.com/db"
)

// Existing carts have no group snapshot. Use the schedule in force at upgrade.
func observeCartTiers(ctx context.Context) error {
	_, err := db.Exec(ctx, `WITH schedules AS (
 SELECT g.id, jsonb_agg(jsonb_build_object(
   'minimum_quantity', t.minimum_quantity,
   'basis_points', CASE WHEN g.quantity_markup THEN -t.basis_points ELSE t.basis_points END
 ) ORDER BY t.minimum_quantity DESC) AS tiers
 FROM customer_groups g JOIN customer_group_quantity_tiers t ON t.group_id=g.id
 WHERE g.quantity_discounts_enabled GROUP BY g.id
 )
 UPDATE shop_cart_items i SET price_observation = i.price_observation || jsonb_build_object('tiers',s.tiers)
 FROM shop_carts c LEFT JOIN customers u ON u.id=c.customer_id
 JOIN schedules s ON s.id=coalesce(u.group_id,(SELECT default_customer_group_id FROM shop_checkout_settings WHERE id=1))
 WHERE i.cart_id=c.id AND i.price_observation IS NOT NULL AND NOT jsonb_exists(i.price_observation,'tiers')`)
	return err
}
