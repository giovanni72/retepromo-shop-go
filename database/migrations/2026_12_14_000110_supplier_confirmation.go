package migrations

import (
	"context"
	"go.laravel.com/db"
)

func supplierConfirmation(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE shop_orders ADD COLUMN supplier_pending boolean NOT NULL DEFAULT false`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE TABLE shop_supplier_confirmations(
 order_id bigint NOT NULL REFERENCES shop_orders(id) ON DELETE CASCADE,
 revision bigint NOT NULL, admin_id bigint NOT NULL, confirmed_at timestamptz NOT NULL,
 PRIMARY KEY(order_id,revision))`)
	return err
}
