package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func addOnlinePaymentActions(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_payment_attempts", func(t *schema.Blueprint) {
		t.Timestamp("started_at").Nullable()
		t.Timestamp("cancel_requested_at").Nullable()
		t.ForeignID("cancel_admin_id").Nullable().References("users", "id").NullOnDelete()
		t.String("cancel_reason").Length(1000).Default("")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.Timestamp("refunded_at").Nullable()
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		`UPDATE shop_payment_attempts SET started_at=created_at`,
		`ALTER TABLE shop_orders DROP CONSTRAINT shop_orders_payment_status,
			ADD CONSTRAINT shop_orders_payment_status CHECK (payment_status IN ('pending','paid','refunded'))`,
		`CREATE OR REPLACE FUNCTION shop_guard_order_status() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE selected_role text;
		BEGIN
			SELECT role INTO STRICT selected_role FROM shop_order_statuses WHERE id = NEW.display_status_id;
			IF TG_OP = 'UPDATE' THEN
				IF NEW.status_revision <>
					OLD.status_revision + (CASE WHEN NEW.display_status_id <> OLD.display_status_id THEN 1 ELSE 0 END)
				THEN RAISE EXCEPTION 'Stale order status' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
			END IF;
			IF (NEW.status = 'cancelled' AND selected_role <> (CASE WHEN NEW.payment_status='refunded' THEN 'refunded' ELSE 'cancelled' END))
				OR (NEW.status = 'placed' AND NEW.fulfillment_status IN ('shipped','delivered') AND selected_role <> NEW.fulfillment_status)
				OR (NEW.status = 'placed' AND NEW.fulfillment_status IN ('pending','preparing')
					AND (selected_role NOT IN ('awaiting','custom','preparing') OR NEW.payment_status='refunded'))
				OR (NEW.fulfillment_status = 'pending' AND selected_role = 'preparing')
			THEN RAISE EXCEPTION 'Use the protected order operation' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
			RETURN NEW;
		END; $$`,
		`DROP TRIGGER shop_order_status_guard ON shop_orders`,
		`CREATE TRIGGER shop_order_status_guard BEFORE INSERT OR UPDATE OF display_status_id, status_revision, status, fulfillment_status, payment_status
			ON shop_orders FOR EACH ROW EXECUTE FUNCTION shop_guard_order_status()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return schema.Create(ctx, "shop_payment_refunds", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("attempt_id").References("shop_payment_attempts", "id").RestrictOnDelete()
		t.ForeignID("admin_id").Nullable().References("users", "id").NullOnDelete()
		t.String("intent_id").Length(180)
		t.String("provider_refund_id").Length(180).Nullable()
		t.String("reference").Length(80).Unique()
		t.String("reason").Length(1000).Default("")
		t.String("state").Length(12).Default("queued")
		t.String("issue").Length(64).Default("")
		t.String("lease_token").Length(40).Nullable()
		t.Timestamp("lease_until").Nullable()
		t.Timestamp("requested_at").Nullable()
		t.Timestamp("next_check_at").Nullable()
		t.Integer("failures").Default(0)
		t.Check("shop_online_refund_state", "state IN ('queued','pending','succeeded','failed','review')")
		t.Check("shop_online_refund_lease", "(lease_token IS NULL) = (lease_until IS NULL)")
		t.Unique("attempt_id")
		t.Index("next_check_at", "id")
	})
}
