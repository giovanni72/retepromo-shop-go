package migrations

import (
	"context"

	"go.laravel.com/db"
)

func equalCategories(ctx context.Context) error {
	_, err := db.Exec(ctx, `
 LOCK TABLE catalog_products, catalog_product_categories, supplier_brands, koala_import_requests IN ACCESS EXCLUSIVE MODE;
 INSERT INTO catalog_product_categories(product_id,category_id)
 SELECT id,category_id FROM catalog_products WHERE category_id IS NOT NULL
 ON CONFLICT DO NOTHING;
 ALTER TABLE catalog_products DROP COLUMN category_id;

 CREATE TABLE supplier_brand_categories (
 supplier text NOT NULL, code text NOT NULL,
 category_id bigint NOT NULL REFERENCES catalog_categories(id) ON DELETE CASCADE,
 PRIMARY KEY(supplier,code,category_id),
 FOREIGN KEY(supplier,code) REFERENCES supplier_brands(supplier,code) ON DELETE CASCADE
 );
 CREATE INDEX supplier_brand_category_lookup ON supplier_brand_categories(category_id);
 INSERT INTO supplier_brand_categories(supplier,code,category_id)
 SELECT supplier,code,category_id FROM supplier_brands WHERE category_id IS NOT NULL;
 ALTER TABLE supplier_brands DROP COLUMN category_id;
 CREATE TRIGGER operation_event AFTER INSERT OR UPDATE OR DELETE ON supplier_brand_categories
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','code');

 ALTER TABLE koala_import_requests ADD COLUMN category_ids jsonb NOT NULL DEFAULT '[]';
 UPDATE koala_import_requests SET category_ids=jsonb_build_array(category_id) WHERE category_id IS NOT NULL;
 ALTER TABLE koala_import_requests DROP COLUMN category_id;
 `)
	return err
}
