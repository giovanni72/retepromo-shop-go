package migrations

import (
	"context"
	"go.laravel.com/db"
)

func supplierSafety(ctx context.Context) error {
	_, err := db.Exec(ctx, `
 ALTER TABLE supplier_profiles ADD COLUMN suspension text NOT NULL DEFAULT '';
 ALTER TABLE supplier_runs ADD COLUMN retryable boolean NOT NULL DEFAULT false, ADD COLUMN mass_outlet boolean NOT NULL DEFAULT false;
 ALTER TABLE supplier_proposals ADD COLUMN invalid boolean NOT NULL DEFAULT false;
 DROP TRIGGER operation_event ON supplier_profiles;
 CREATE TRIGGER operation_event AFTER INSERT OR DELETE OR UPDATE OF name,actor,operation,options,frequency,automatic,suspension ON supplier_profiles FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','id');
 CREATE INDEX supplier_previous_stock ON supplier_runs(profile_id,id DESC) WHERE operation='stock' AND state='completed';
 `)
	return err
}
