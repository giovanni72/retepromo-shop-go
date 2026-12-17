package migrations

import (
	"context"

	"go.laravel.com/db"
)

func groupMarkupAmounts(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE customer_group_quantity_tiers
 DROP CONSTRAINT customer_group_tiers_amount,
 ALTER COLUMN basis_points TYPE bigint,
 ADD CONSTRAINT customer_group_tiers_amount CHECK (
 minimum_quantity BETWEEN 1 AND 999999 AND basis_points > 0)`)
	return err
}
