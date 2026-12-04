package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func sharePaymentStatusRevision(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_order_status_history", func(t *schema.Blueprint) {
		t.Index("status_id")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "shop_checkout_methods", func(t *schema.Blueprint) {
		t.Index("initial_status_id")
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		`CREATE TRIGGER order_status_configuration_lock BEFORE INSERT OR UPDATE OR DELETE ON shop_order_statuses
			FOR EACH STATEMENT EXECUTE FUNCTION lock_checkout_method_configuration()`,
		`CREATE FUNCTION record_order_status_configuration_revision() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NULL; END IF;
			UPDATE shop_checkout_method_revisions SET payment_revision = payment_revision + 1 WHERE id = 1;
			RETURN NULL;
		END; $$`,
		`CREATE TRIGGER order_status_configuration_revision AFTER INSERT OR UPDATE OR DELETE ON shop_order_statuses
			FOR EACH ROW EXECUTE FUNCTION record_order_status_configuration_revision()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
