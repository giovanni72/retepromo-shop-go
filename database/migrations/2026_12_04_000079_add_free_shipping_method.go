package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addFreeShippingMethod(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE shop_checkout_methods
		DROP CONSTRAINT shop_checkout_methods_kind,
		ADD CONSTRAINT shop_checkout_methods_kind CHECK (
			kind IN ('courier','pickup','free_shipping','bank_transfer','cash_on_delivery','online_checkout')),
		DROP CONSTRAINT shop_checkout_methods_delivery,
		ADD CONSTRAINT shop_checkout_methods_delivery CHECK (
			delivery_days IS NULL OR (delivery_days BETWEEN 0 AND 365 AND kind IN ('courier','pickup','free_shipping'))),
		ADD CONSTRAINT shop_checkout_methods_free_shipping CHECK (
			kind <> 'free_shipping' OR (fee_kind = 'fixed' AND fee_value = 0 AND threshold_cents = 0 AND tax_class_id IS NULL))`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE OR REPLACE FUNCTION record_checkout_method_revision() RETURNS trigger LANGUAGE plpgsql AS $$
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
			      CASE WHEN prior IN ('courier','pickup','free_shipping') OR selected IN ('courier','pickup','free_shipping') THEN 1 ELSE 0 END,
			    payment_revision = payment_revision +
			      CASE WHEN prior NOT IN ('courier','pickup','free_shipping') OR selected NOT IN ('courier','pickup','free_shipping') THEN 1 ELSE 0 END
			WHERE id = 1;
		END IF;
		RETURN NULL;
	END; $$`)
	return err
}
