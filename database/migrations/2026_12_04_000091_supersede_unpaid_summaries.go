package migrations

import (
	"context"

	"go.laravel.com/db"
)

func supersedeUnpaidSummaries(ctx context.Context) error {
	_, err := db.Exec(ctx, `UPDATE shop_order_receipts AS n SET discarded_at = CURRENT_TIMESTAMP
		FROM shop_orders AS o WHERE n.order_id = o.id AND o.payment_status = 'paid'
			AND o.snapshot->'payment'->>'kind' IN ('bank_transfer', 'cash_on_delivery')
			AND n.kind = 'receipt' AND n.sequence = 0 AND n.sent_at IS NULL AND n.discarded_at IS NULL`)
	return err
}
