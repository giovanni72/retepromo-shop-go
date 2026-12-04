package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createOperationEvents(ctx context.Context) error {
	if err := schema.Create(ctx, "operation_events", func(t *schema.Blueprint) {
		t.ID()
		t.Timestamp("created_at")
		t.String("area").Length(12)
		t.String("resource").Length(64)
		t.String("resource_key").Length(160)
		t.String("action").Length(6)
		t.BigInteger("administrator_id").Nullable()
		t.Index("area", "id")
		t.Check("operation_events_area", "area IN ('orders','catalog','pages','settings','access')")
		t.Check("operation_events_action", "action IN ('INSERT','UPDATE','DELETE')")
		t.Check("operation_events_key", "char_length(resource_key) > 0")
		t.Check("operation_events_actor", "administrator_id > 0")
	}); err != nil {
		return err
	}

	for _, statement := range []string{
		`CREATE FUNCTION record_operation_event() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE row_key text;
		BEGIN
			IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NULL; END IF;
			IF TG_OP = 'DELETE' THEN
				row_key := to_jsonb(OLD)->>TG_ARGV[1];
			ELSE
				row_key := to_jsonb(NEW)->>TG_ARGV[1];
			END IF;
			INSERT INTO operation_events (created_at, area, resource, resource_key, action, administrator_id)
			VALUES (clock_timestamp(), TG_ARGV[0], TG_TABLE_NAME, row_key, TG_OP,
				nullif(current_setting('retepromo.administrator_id', true), '')::bigint);
			RETURN NULL;
		END; $$`,
		`CREATE FUNCTION protect_operation_events() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			RAISE EXCEPTION 'Operation events are append-only' USING ERRCODE = '23514';
		END; $$`,
		`CREATE TRIGGER operation_event_immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON operation_events
			FOR EACH STATEMENT EXECUTE FUNCTION protect_operation_events()`,
		`CREATE TRIGGER operation_event_insert AFTER INSERT ON users FOR EACH ROW
			WHEN (NEW.is_admin) EXECUTE FUNCTION record_operation_event('access', 'id')`,
		`CREATE TRIGGER operation_event_delete AFTER DELETE ON users FOR EACH ROW
			WHEN (OLD.is_admin) EXECUTE FUNCTION record_operation_event('access', 'id')`,
		`CREATE TRIGGER operation_event_update AFTER UPDATE ON users FOR EACH ROW
			WHEN ((OLD.is_admin OR NEW.is_admin) AND
				(OLD.name, OLD.email, OLD.is_admin, OLD.admin_role_id, OLD.admin_active, OLD.admin_access_version,
				 OLD.admin_locale, OLD.admin_avatar_version) IS DISTINCT FROM
				(NEW.name, NEW.email, NEW.is_admin, NEW.admin_role_id, NEW.admin_active, NEW.admin_access_version,
				 NEW.admin_locale, NEW.admin_avatar_version))
			EXECUTE FUNCTION record_operation_event('access', 'id')`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	for _, source := range []struct{ area, table, key string }{
		{"access", "admin_roles", "id"},
		{"catalog", "catalog_products", "id"},
		{"catalog", "catalog_products_translations", "entity_id"},
		{"catalog", "catalog_variants", "id"},
		{"catalog", "catalog_categories", "id"},
		{"catalog", "catalog_categories_translations", "entity_id"},
		{"catalog", "catalog_brands", "id"},
		{"catalog", "catalog_brands_translations", "entity_id"},
		{"catalog", "catalog_options", "id"},
		{"catalog", "catalog_option_values", "id"},
		{"catalog", "catalog_product_categories", "product_id"},
		{"pages", "store_pages", "id"},
		{"pages", "store_home_banners", "id"},
		{"orders", "shop_orders", "id"},
		{"orders", "shop_order_events", "order_id"},
		{"orders", "shop_order_status_history", "order_id"},
		{"orders", "shop_order_commercial_history", "order_id"},
		{"orders", "shop_payment_attempts", "order_id"},
		{"orders", "shop_payment_refunds", "attempt_id"},
		{"settings", "shop_order_statuses", "id"},
		{"settings", "shop_coupons", "id"},
		{"settings", "shop_checkout_methods", "id"},
		{"settings", "shop_checkout_settings", "id"},
		{"settings", "store_identity", "id"},
		{"settings", "store_regional_settings", "id"},
		{"settings", "store_smtp_settings", "id"},
		{"settings", "customer_field_policy", "id"},
		{"settings", "customer_registration_settings", "id"},
		{"settings", "catalog_tax_settings", "id"},
		{"settings", "catalog_tax_rates", "id"},
		{"settings", "catalog_tax_classes", "id"},
		{"settings", "catalog_tax_rules", "id"},
		{"settings", "catalog_tax_zones", "id"},
		{"settings", "catalog_tax_zone_countries", "zone_id"},
		{"settings", "catalog_tax_zone_rules", "zone_id"},
	} {
		statement := fmt.Sprintf(`CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON %s
			FOR EACH ROW EXECUTE FUNCTION record_operation_event('%s', '%s')`, source.table, source.area, source.key)
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
