package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createOrderStatuses(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_order_statuses", func(t *schema.Blueprint) {
		t.ID()
		t.String("name_it").Length(120)
		t.String("name_en").Length(120)
		t.String("color").Length(7)
		t.String("role").Length(16).Default("custom")
		t.Integer("sort_order").Default(0)
		t.BigInteger("revision").Default(0)
		t.Check("shop_order_status_catalog_role", "role IN ('custom','awaiting','preparing','shipped','delivered','cancelled','refunded')")
		t.Check("shop_order_status_catalog_color", "color ~ '^#[0-9a-f]{6}$'")
		t.Check("shop_order_status_catalog_position", "sort_order BETWEEN 0 AND 9999")
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		"CREATE UNIQUE INDEX shop_order_status_name_it ON shop_order_statuses (lower(name_it))",
		"CREATE UNIQUE INDEX shop_order_status_name_en ON shop_order_statuses (lower(name_en))",
		"CREATE UNIQUE INDEX shop_order_status_system_roles ON shop_order_statuses (role) WHERE role <> 'custom'",
		`INSERT INTO shop_order_statuses (name_it, name_en, color, role, sort_order) VALUES
			('In attesa di pagamento', 'Awaiting payment', '#a16207', 'awaiting', 0),
			('Pagato', 'Paid', '#16803c', 'custom', 10),
			('In lavorazione', 'Processing', '#2563eb', 'preparing', 20),
			('Spedito', 'Shipped', '#7c3aed', 'shipped', 30),
			('Consegnato', 'Delivered', '#0f766e', 'delivered', 40),
			('Annullato', 'Cancelled', '#dc2626', 'cancelled', 50),
			('Rimborsato', 'Refunded', '#64748b', 'refunded', 60)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	awaiting, err := db.Table("shop_order_statuses").WhereEq("role", "awaiting").Value[int64](ctx, "id")
	if err != nil {
		return err
	}
	if err := schema.Alter(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.ForeignID("display_status_id").Default(awaiting).References("shop_order_statuses", "id").RestrictOnDelete()
		t.BigInteger("status_revision").Default(0)
		t.Index("display_status_id", "id")
		t.Check("shop_orders_display_status_revision", "status_revision >= 0")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "shop_checkout_methods", func(t *schema.Blueprint) {
		t.ForeignID("initial_status_id").Nullable().References("shop_order_statuses", "id").RestrictOnDelete()
		t.Check("shop_method_initial_status_uses_payment", "initial_status_id IS NULL OR kind IN ('bank_transfer', 'cash_on_delivery')")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "shop_order_status_history", func(t *schema.Blueprint) {
		t.ID()
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.ForeignID("status_id").References("shop_order_statuses", "id").RestrictOnDelete()
		t.ForeignID("admin_id").Nullable().References("users", "id").NullOnDelete()
		t.BigInteger("revision")
		t.String("name_it").Length(120)
		t.String("name_en").Length(120)
		t.String("color").Length(7)
		t.Timestamp("created_at")
		t.Unique("order_id", "revision")
	}); err != nil {
		return err
	}
	return installOrderStatusRules(ctx)
}

func installOrderStatusRules(ctx context.Context) error {
	for _, statement := range []string{
		`ALTER TABLE shop_orders DROP CONSTRAINT shop_orders_fulfillment_status,
			ADD CONSTRAINT shop_orders_fulfillment_status CHECK (fulfillment_status IN ('pending','preparing','shipped','delivered'))`,
		`UPDATE shop_orders AS o SET display_status_id = s.id FROM shop_order_statuses AS s
			WHERE s.role = CASE WHEN o.status = 'cancelled' THEN 'cancelled'
			WHEN o.fulfillment_status IN ('shipped','delivered') THEN o.fulfillment_status ELSE 'awaiting' END`,
		`INSERT INTO shop_order_status_history (order_id,status_id,admin_id,revision,name_it,name_en,color,created_at)
			SELECT o.id,s.id,e.admin_id,row_number() OVER (PARTITION BY o.id ORDER BY prior.position)-1,
				s.name_it,s.name_en,s.color,prior.created_at
			FROM shop_orders AS o
			CROSS JOIN LATERAL (VALUES
				(0, 'awaiting', '', o.created_at),
				(1, 'shipped', 'shipment', CASE WHEN o.fulfillment_status IN ('shipped','delivered')
					THEN coalesce(o.shipped_at,o.created_at) END),
				(2, 'delivered', 'delivery', CASE WHEN o.fulfillment_status='delivered' THEN coalesce(o.delivered_at,o.created_at) END),
				(3, 'cancelled', 'cancel', CASE WHEN o.status='cancelled' THEN coalesce(o.cancelled_at,o.created_at) END)
			) AS prior(position,role,action,created_at)
			JOIN shop_order_statuses AS s ON s.role=prior.role
			LEFT JOIN shop_order_events AS e ON e.order_id=o.id AND e.action=prior.action
			WHERE prior.created_at IS NOT NULL`,
		`UPDATE shop_orders AS o SET status_revision=h.revision FROM (
			SELECT order_id, max(revision) AS revision FROM shop_order_status_history GROUP BY order_id
		) AS h WHERE o.id=h.order_id`,
		`CREATE FUNCTION shop_guard_order_status() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE selected_role text;
		BEGIN
			SELECT role INTO STRICT selected_role FROM shop_order_statuses WHERE id = NEW.display_status_id;
			IF TG_OP = 'UPDATE' THEN
				IF NEW.status_revision <>
					OLD.status_revision + (CASE WHEN NEW.display_status_id <> OLD.display_status_id THEN 1 ELSE 0 END)
				THEN RAISE EXCEPTION 'Stale order status' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
			END IF;
			IF (NEW.status = 'cancelled' AND selected_role <> 'cancelled')
				OR (NEW.status = 'placed' AND NEW.fulfillment_status IN ('shipped','delivered') AND selected_role <> NEW.fulfillment_status)
				OR (NEW.status = 'placed' AND NEW.fulfillment_status IN ('pending','preparing')
					AND selected_role NOT IN ('awaiting','custom','preparing'))
				OR (NEW.fulfillment_status = 'pending' AND selected_role = 'preparing')
			THEN RAISE EXCEPTION 'Use the protected order operation' USING ERRCODE='23514',CONSTRAINT='shop_order_status_transition'; END IF;
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER shop_order_status_guard BEFORE INSERT OR UPDATE OF display_status_id, status_revision, status, fulfillment_status
			ON shop_orders FOR EACH ROW EXECUTE FUNCTION shop_guard_order_status()`,
		`CREATE FUNCTION shop_guard_checkout_initial_status() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.initial_status_id IS NOT NULL AND NOT EXISTS
				(SELECT 1 FROM shop_order_statuses WHERE id=NEW.initial_status_id AND role IN ('awaiting','custom','preparing'))
			THEN RAISE EXCEPTION 'Invalid initial order status' USING ERRCODE='23514',CONSTRAINT='shop_method_initial_order_status'; END IF;
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER shop_checkout_initial_status_guard BEFORE INSERT OR UPDATE OF initial_status_id
			ON shop_checkout_methods FOR EACH ROW EXECUTE FUNCTION shop_guard_checkout_initial_status()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
