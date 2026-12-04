package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func recordOrderStockMovements(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_order_stock_movements", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		table.BigInteger("revision")
		table.BigInteger("product_id")
		table.BigInteger("variant_id")
		table.String("code").Length(64)
		table.String("kind").Length(6)
		table.String("source").Length(16)
		table.Integer("quantity")
		table.Integer("stock_after").Nullable()
		table.Timestamp("created_at")
		table.Unique("order_id", "revision", "product_id", "variant_id", "kind")
		table.Index("order_id", "id")
		table.Check("shop_order_stock_movement_values", "revision >= 0 AND product_id > 0 AND variant_id >= 0 AND quantity BETWEEN 1 AND 999999")
		table.Check("shop_order_stock_movement_kind", "kind IN ('debit', 'credit')")
		table.Check("shop_order_stock_movement_source", "source IN ('legacy', 'confirmation', 'revision', 'cancellation', 'refund', 'expiry') AND ((source = 'legacy') = (stock_after IS NULL)) AND (stock_after BETWEEN 0 AND 999999 OR stock_after IS NULL)")
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO shop_order_stock_movements
		(order_id, revision, product_id, variant_id, code, kind, source, quantity, created_at)
		SELECT o.id, o.commercial_revision, l.product_id, l.variant_id, l.code, 'debit', 'legacy', l.quantity,
			COALESCE(h.created_at, o.created_at)
		FROM shop_orders o
		LEFT JOIN shop_order_commercial_history h ON h.order_id = o.id AND h.revision = o.commercial_revision
		CROSS JOIN LATERAL jsonb_to_recordset(
			CASE WHEN jsonb_typeof(o.snapshot->'lines') = 'array' THEN o.snapshot->'lines' ELSE '[]'::jsonb END
		) AS l(product_id bigint, variant_id bigint, code text, quantity integer, stock_managed boolean)
		WHERE o.status = 'placed' AND l.stock_managed`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `CREATE FUNCTION reject_order_stock_movement_changes() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'order stock movements are immutable';
		END;
		$$`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE TRIGGER order_stock_movements_immutable
		BEFORE UPDATE OR DELETE ON shop_order_stock_movements
		FOR EACH ROW EXECUTE FUNCTION reject_order_stock_movement_changes()`)
	return err
}
