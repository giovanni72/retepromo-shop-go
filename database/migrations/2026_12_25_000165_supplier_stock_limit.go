package migrations

import (
	"context"
	"go.laravel.com/db"
)

func supplierStockLimit(ctx context.Context) error {
	// Changing settings invalidates connection checks, but not a reserved Basic API slot.
	_, err := db.Exec(ctx, `
 CREATE OR REPLACE FUNCTION revise_supplier() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 NEW.revision := OLD.revision + 1;
 NEW.checks := '{}';
 IF OLD.id='basic' AND OLD.checks->'availability' IS NOT NULL THEN
  NEW.checks := jsonb_build_object('availability', OLD.checks->'availability');
 END IF;
 RETURN NEW;
 END; $$;
 `)
	return err
}
