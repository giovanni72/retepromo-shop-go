package migrations

import (
	"context"

	"go.laravel.com/db"
)

func purchaseChecks(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE shop_purchase_check (
 id smallint PRIMARY KEY CHECK (id=1),
 checked_at timestamptz NOT NULL,
 fingerprint text NOT NULL,
 status text NOT NULL,
 issues integer NOT NULL,
 report jsonb NOT NULL
 ); CREATE INDEX purchase_last_email_test ON shop_order_receipts(id) WHERE kind='test'`)
	return err
}
