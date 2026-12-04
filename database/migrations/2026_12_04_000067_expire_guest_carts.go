package migrations

import (
	"context"

	"go.laravel.com/db"
)

func expireGuestCarts(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE shop_carts ADD COLUMN expires_at timestamp
		DEFAULT ((CURRENT_TIMESTAMP AT TIME ZONE 'UTC') + INTERVAL '30 days')`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE shop_carts SET expires_at = NULL WHERE customer_id IS NOT NULL`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE INDEX shop_guest_carts_expiry ON shop_carts (expires_at, id) WHERE customer_id IS NULL`)
	return err
}
