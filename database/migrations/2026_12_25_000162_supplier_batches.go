package migrations

import (
	"context"
	"go.laravel.com/db"
)

func supplierBatches(ctx context.Context) error {
	_, err := db.Exec(ctx, `
 CREATE TABLE supplier_proposals (
 run_id bigint REFERENCES supplier_runs(id) ON DELETE CASCADE,
 sku text NOT NULL, amount bigint NOT NULL CHECK(amount>=0),PRIMARY KEY(run_id,sku));
 ALTER TABLE supplier_runs ADD COLUMN profile_id bigint, ADD COLUMN attempts integer NOT NULL DEFAULT 0,
 ADD COLUMN retry_at timestamptz;
 CREATE INDEX supplier_profile_runs ON supplier_runs(profile_id,state);
 INSERT INTO supplier_proposals SELECT price_run,sku,net FROM supplier_values JOIN supplier_runs ON price_run=id WHERE state IN ('review','previewing','applying','paused_previewing','paused_applying');
 INSERT INTO supplier_proposals SELECT stock_run,sku,stock FROM supplier_values JOIN supplier_runs ON stock_run=id WHERE state IN ('review','previewing','applying','paused_previewing','paused_applying');
 UPDATE supplier_values SET price_run=NULL,net=NULL WHERE price_run IN (SELECT id FROM supplier_runs WHERE state<>'completed');
 UPDATE supplier_values SET stock_run=NULL,stock=NULL WHERE stock_run IN (SELECT id FROM supplier_runs WHERE state<>'completed');
 CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON suppliers FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','id');
 CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON supplier_profiles FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','id');
 CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON supplier_brands FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','code');
 CREATE TRIGGER operation_event AFTER INSERT OR DELETE OR UPDATE OF protected,primary_source,product_id ON supplier_links FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','item_id');
 CREATE TRIGGER operation_event AFTER UPDATE OF excluded,brand ON supplier_products FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','id');
 CREATE TRIGGER operation_event AFTER UPDATE OF state ON supplier_runs FOR EACH ROW WHEN (OLD.state IS DISTINCT FROM NEW.state AND nullif(current_setting('retepromo.administrator_id',true),'') IS NOT NULL) EXECUTE FUNCTION record_operation_event('catalog','id');
 `)
	return err
}
