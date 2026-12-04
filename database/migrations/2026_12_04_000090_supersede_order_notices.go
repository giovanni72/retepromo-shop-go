package migrations

import (
	"context"

	"go.laravel.com/db"
)

func supersedeOrderNotices(ctx context.Context) error {
	for _, statement := range []string{
		`WITH latest_fulfillment AS (
			SELECT DISTINCT ON (order_id) order_id, action, sequence
			FROM shop_order_events WHERE action IN ('shipment', 'tracking', 'delivery') ORDER BY order_id, id DESC
		)
		UPDATE shop_order_receipts AS n SET discarded_at = CURRENT_TIMESTAMP
		FROM latest_fulfillment AS e WHERE n.order_id = e.order_id AND n.sent_at IS NULL AND n.discarded_at IS NULL
			AND n.kind IN ('shipment', 'tracking', 'delivery')
			AND (n.kind <> e.action OR (n.kind = 'tracking' AND n.sequence <> e.sequence))`,
		`UPDATE shop_order_receipts AS n SET discarded_at = CURRENT_TIMESTAMP
		FROM shop_orders AS o WHERE n.order_id = o.id AND n.sent_at IS NULL AND n.discarded_at IS NULL
			AND ((n.kind IN ('receipt', 'staff_order') AND (n.revision < o.commercial_revision OR o.status = 'cancelled'))
				OR (n.kind IN ('receipt', 'payment') AND o.payment_status = 'refunded'))`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
