package migrations

import (
	"context"

	"go.laravel.com/db"
)

func mockupSetting(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE shop_checkout_settings ADD COLUMN mockup_enabled boolean NOT NULL DEFAULT true`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE OR REPLACE FUNCTION create_order_mockup() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
    IF (TG_OP='INSERT' OR NEW.commercial_revision <> OLD.commercial_revision)
        AND EXISTS (SELECT 1 FROM shop_checkout_settings WHERE id=1 AND mockup_enabled) THEN
        INSERT INTO order_mockups(order_id,revision,state) VALUES(NEW.id,NEW.commercial_revision,initial_mockup_state(NEW.snapshot));
    END IF;
    RETURN NEW;
 END; $$`)
	return err
}
