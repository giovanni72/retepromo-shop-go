package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createOrderReceipts(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_checkout_settings", func(t *schema.Blueprint) {
		t.Boolean("order_receipt_enabled").Default(false)
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_order_receipts", func(t *schema.Blueprint) {
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.Primary("order_id")
		t.Integer("attempts").Default(0)
		t.Timestamp("next_attempt_at")
		t.Timestamp("lease_until").Nullable()
		t.String("lease_token").Length(40).Nullable()
		t.Timestamp("sent_at").Nullable()
		t.Timestamp("discarded_at").Nullable()
		t.Index("sent_at", "next_attempt_at")
	})
}
