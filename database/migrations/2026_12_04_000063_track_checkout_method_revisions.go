package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func trackCheckoutMethodRevisions(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_checkout_method_revisions", func(t *schema.Blueprint) {
		t.ID()
		t.BigInteger("shipping_revision").Default(0)
		t.BigInteger("payment_revision").Default(0)
		t.Check("shop_checkout_method_revisions_singleton", "id = 1")
		t.Check("shop_checkout_method_revisions_nonnegative", "shipping_revision >= 0 AND payment_revision >= 0")
	}); err != nil {
		return err
	}
	if err := db.Table("shop_checkout_method_revisions").Insert(ctx, db.Values{"id": 1}); err != nil {
		return err
	}

	for _, statement := range []string{
		`CREATE FUNCTION lock_checkout_method_configuration() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			PERFORM id FROM catalog_tax_settings WHERE id = 1 FOR UPDATE;
			RETURN NULL;
		END; $$`,
		`CREATE FUNCTION record_checkout_method_revision() RETURNS trigger LANGUAGE plpgsql AS $$
		DECLARE prior text; selected text;
		BEGIN
			IF TG_OP = 'UPDATE' AND NEW IS NOT DISTINCT FROM OLD THEN RETURN NULL; END IF;
			IF TG_TABLE_NAME = 'shop_checkout_methods' THEN
				IF TG_OP <> 'INSERT' THEN prior := OLD.kind; END IF;
				IF TG_OP <> 'DELETE' THEN selected := NEW.kind; END IF;
			ELSE
				IF TG_OP <> 'INSERT' THEN
					SELECT kind INTO prior FROM shop_checkout_methods WHERE id = OLD.method_id;
				END IF;
				IF TG_OP <> 'DELETE' THEN
					SELECT kind INTO selected FROM shop_checkout_methods WHERE id = NEW.method_id;
				END IF;
			END IF;
			IF prior IS NOT NULL OR selected IS NOT NULL THEN
				UPDATE shop_checkout_method_revisions
				SET shipping_revision = shipping_revision +
					    CASE WHEN prior IN ('courier', 'pickup') OR selected IN ('courier', 'pickup') THEN 1 ELSE 0 END,
				    payment_revision = payment_revision +
					    CASE WHEN prior NOT IN ('courier', 'pickup') OR selected NOT IN ('courier', 'pickup') THEN 1 ELSE 0 END
				WHERE id = 1;
			END IF;
			RETURN NULL;
		END; $$`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	for _, table := range []string{"shop_checkout_methods", "shop_checkout_destinations"} {
		// Respect the checkout lock before touching any method or destination rows.
		for _, definition := range []string{
			`CREATE TRIGGER checkout_method_lock BEFORE INSERT OR UPDATE OR DELETE ON %s
				FOR EACH STATEMENT EXECUTE FUNCTION lock_checkout_method_configuration()`,
			`CREATE TRIGGER checkout_method_revision AFTER INSERT OR UPDATE OR DELETE ON %s
				FOR EACH ROW EXECUTE FUNCTION record_checkout_method_revision()`,
		} {
			if _, err := db.Exec(ctx, fmt.Sprintf(definition, table)); err != nil {
				return err
			}
		}
	}
	return nil
}
