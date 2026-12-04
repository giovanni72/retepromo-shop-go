package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addOrderOutcomeNotices(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_checkout_settings", func(t *schema.Blueprint) {
		t.Boolean("order_cancel_notice_enabled").Default(false)
		t.Boolean("order_refund_notice_enabled").Default(false)
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `ALTER TABLE shop_order_receipts ADD COLUMN kind varchar(12) NOT NULL DEFAULT 'receipt',
		DROP CONSTRAINT shop_order_receipts_pkey, ADD PRIMARY KEY (order_id, revision, kind),
		ADD CONSTRAINT shop_order_receipt_kind CHECK (kind IN ('receipt','cancelled','refunded'))`)
	return err
}
