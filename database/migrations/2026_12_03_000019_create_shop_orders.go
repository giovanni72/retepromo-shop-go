package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createShopOrders(ctx context.Context) error {
	return schema.Create(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("customer_id").Nullable().References("customers", "id").NullOnDelete()
		t.BigInteger("cart_id")
		t.BigInteger("cart_revision")
		t.String("status").Length(20).Default("placed")
		t.String("payment_status").Length(20).Default("pending")
		t.String("fulfillment_status").Length(20).Default("pending")
		t.BigInteger("gross_cents")
		t.JSONB("snapshot")
		t.Timestamp("created_at")
		t.Unique("cart_id", "cart_revision")
		t.Index("customer_id", "id")
		t.Check("shop_orders_total", "gross_cents >= 0")
	})
}
