package migrations

import (
	"context"

	"go.laravel.com/db"
)

func groupPricing(ctx context.Context) error {
	for _, statement := range []string{
		"ALTER TABLE customer_groups ADD COLUMN quantity_markup boolean NOT NULL DEFAULT false",
		"ALTER TABLE shop_checkout_settings ADD COLUMN base_customer_group_id bigint REFERENCES customer_groups(id) ON DELETE RESTRICT",
		`UPDATE shop_checkout_settings SET base_customer_group_id = COALESCE(
      (SELECT id FROM customer_groups WHERE id = 1), default_customer_group_id),
      guest_group_id = NULL WHERE id = 1`,
		"ALTER TABLE shop_checkout_settings ALTER COLUMN base_customer_group_id SET DEFAULT 1, ALTER COLUMN base_customer_group_id SET NOT NULL",
		`UPDATE customer_groups SET name_it = 'Clienti default'
     WHERE id = 1 AND name_it = 'Clienti'
     AND NOT EXISTS (SELECT 1 FROM customer_groups WHERE lower(name_it) = 'clienti default')`,
		"UPDATE customer_groups SET quantity_discounts_for_guests = false WHERE quantity_discounts_for_guests",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
