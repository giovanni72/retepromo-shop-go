package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func trackFiscalRevision(ctx context.Context) error {
	if err := schema.Alter(ctx, "catalog_tax_settings", func(t *schema.Blueprint) {
		t.BigInteger("revision").Default(0)
		t.Check("catalog_tax_settings_revision", "revision >= 0")
	}); err != nil {
		return err
	}

	for _, statement := range []string{
		`CREATE FUNCTION advance_fiscal_revision() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			UPDATE catalog_tax_settings SET revision = revision + 1 WHERE id = 1;
			RETURN NULL;
		END; $$`,
		`CREATE FUNCTION revise_fiscal_settings() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			NEW.revision := OLD.revision + 1;
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER fiscal_settings_revision BEFORE UPDATE ON catalog_tax_settings
			FOR EACH ROW WHEN ((to_jsonb(OLD) - 'revision') IS DISTINCT FROM (to_jsonb(NEW) - 'revision'))
			EXECUTE FUNCTION revise_fiscal_settings()`,
		"DROP TRIGGER operation_event ON catalog_tax_settings",
		`CREATE TRIGGER operation_event AFTER UPDATE ON catalog_tax_settings
			FOR EACH ROW WHEN ((to_jsonb(OLD) - 'revision') IS DISTINCT FROM (to_jsonb(NEW) - 'revision'))
			EXECUTE FUNCTION record_operation_event('settings', 'id')`,
		`CREATE TRIGGER operation_event_lifecycle AFTER INSERT OR DELETE ON catalog_tax_settings
			FOR EACH ROW EXECUTE FUNCTION record_operation_event('settings', 'id')`,
		`CREATE TRIGGER checkout_guest_fiscal_revision AFTER UPDATE OF guest_enabled ON shop_checkout_settings
			FOR EACH ROW WHEN (OLD.guest_enabled IS DISTINCT FROM NEW.guest_enabled)
			EXECUTE FUNCTION advance_fiscal_revision()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}

	// Acquire the settings lock before taking any fiscal reference row locks.
	for _, table := range []string{
		"catalog_tax_rates", "catalog_tax_classes", "catalog_tax_rules",
		"catalog_tax_zones", "catalog_tax_zone_countries", "catalog_tax_zone_rules",
		"shop_checkout_countries",
	} {
		statement := fmt.Sprintf(`CREATE TRIGGER fiscal_revision BEFORE INSERT OR UPDATE OR DELETE ON %s
			FOR EACH STATEMENT EXECUTE FUNCTION advance_fiscal_revision()`, table)
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
