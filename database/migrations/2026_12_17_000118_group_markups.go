package migrations

import (
	"context"

	"go.laravel.com/db"
)

func groupMarkups(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE customer_group_quantity_tiers
 DROP CONSTRAINT customer_group_tiers_amount,
 ADD CONSTRAINT customer_group_tiers_amount CHECK (
 minimum_quantity BETWEEN 1 AND 999999 AND basis_points BETWEEN 1 AND 36000)`)
	return err
}
