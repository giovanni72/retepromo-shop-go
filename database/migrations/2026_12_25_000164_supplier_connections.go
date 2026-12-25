package migrations

import (
	"context"
	"go.laravel.com/db"
)

func supplierConnections(ctx context.Context) error {
	_, err := db.Exec(ctx, `
 ALTER TABLE suppliers ADD COLUMN connections jsonb NOT NULL DEFAULT '{}',
 ADD COLUMN vault jsonb NOT NULL DEFAULT '{}',
 ADD COLUMN checks jsonb NOT NULL DEFAULT '{}',
 ADD COLUMN revision bigint NOT NULL DEFAULT 1;
 UPDATE suppliers SET connections='{"portal":"https://action-wear.com/customer/account/login/"}' WHERE id='camac';
 CREATE FUNCTION revise_supplier() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN
 NEW.revision := OLD.revision + 1;
 NEW.checks := '{}';
 RETURN NEW;
 END; $$;
 CREATE TRIGGER revise_supplier BEFORE UPDATE OF settings,connections,vault,catalog_secret,stock_secret,active,name ON suppliers
 FOR EACH ROW EXECUTE FUNCTION revise_supplier();
 `)
	return err
}
