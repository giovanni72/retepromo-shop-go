package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func recordOrderOperations(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.String("tracking_code").Length(120).Default("")
		t.Timestamp("paid_at").Nullable()
		t.Timestamp("shipped_at").Nullable()
		t.Timestamp("delivered_at").Nullable()
		t.Timestamp("cancelled_at").Nullable()
		t.Check("shop_orders_status", "status IN ('placed','cancelled')")
		t.Check("shop_orders_payment_status", "payment_status IN ('pending','paid')")
		t.Check("shop_orders_fulfillment_status", "fulfillment_status IN ('pending','shipped','delivered')")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_order_events", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.ForeignID("admin_id").Nullable().References("users", "id").NullOnDelete()
		t.String("action").Length(20)
		t.Text("note").Default("")
		t.Timestamp("created_at")
		t.Unique("order_id", "action")
	})
}
