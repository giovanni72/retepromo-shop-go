package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createAdminOrderDrafts(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE shop_orders
		ALTER COLUMN cart_id DROP NOT NULL, ALTER COLUMN cart_revision DROP NOT NULL,
		ADD CONSTRAINT shop_orders_cart_pair CHECK ((cart_id IS NULL) = (cart_revision IS NULL))`); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.BigInteger("commercial_revision").Default(0)
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `ALTER TABLE shop_order_receipts ADD COLUMN revision bigint NOT NULL DEFAULT 0,
		DROP CONSTRAINT shop_order_receipts_pkey, ADD PRIMARY KEY (order_id, revision)`); err != nil {
		return err
	}
	if err := schema.Create(ctx, "shop_order_drafts", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("order_id").Nullable().References("shop_orders", "id").RestrictOnDelete()
		t.ForeignID("published_order_id").Nullable().References("shop_orders", "id").RestrictOnDelete()
		t.ForeignID("admin_id").Nullable().References("users", "id").NullOnDelete()
		t.BigInteger("revision").Default(0)
		t.BigInteger("base_revision").Default(0)
		t.JSONB("details")
		t.Timestamp("updated_at")
		t.Index("published_order_id", "updated_at", "id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_order_commercial_history", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.ForeignID("admin_id").Nullable().References("users", "id").NullOnDelete()
		t.ForeignID("draft_id").References("shop_order_drafts", "id").RestrictOnDelete()
		t.BigInteger("revision")
		t.String("reason").Length(1000)
		t.JSONB("previous").Nullable()
		t.JSONB("snapshot")
		t.JSONB("stock_changes")
		t.Timestamp("created_at")
		t.Unique("order_id", "revision")
		t.Unique("draft_id")
	})
}
