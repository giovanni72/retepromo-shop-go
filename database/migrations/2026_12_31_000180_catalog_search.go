package migrations

import (
	"context"

	"go.laravel.com/db"
)

func catalogSearch(ctx context.Context) error {
	_, err := db.Exec(ctx, `
CREATE TABLE store_search_dictionary (
 id smallint PRIMARY KEY CHECK(id=1),
 revision bigint NOT NULL DEFAULT 0,
 entries jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(entries)='array' AND jsonb_array_length(entries)<=200)
);
INSERT INTO store_search_dictionary(id) VALUES(1);
CREATE TRIGGER operation_event AFTER UPDATE ON store_search_dictionary
 FOR EACH ROW EXECUTE FUNCTION record_operation_event('catalog','id');
CREATE TABLE store_search_misses (
 day date NOT NULL,
 term varchar(64) NOT NULL,
 hits bigint NOT NULL DEFAULT 1,
 PRIMARY KEY(day,term)
);
CREATE INDEX catalog_search_words ON catalog_products USING gin(to_tsvector('simple',name || ' ' || model || ' ' || description));
CREATE INDEX catalog_search_reference ON catalog_products (lower(translate(model,' -_./','')));
CREATE INDEX catalog_search_variant_reference ON catalog_variants (lower(translate(sku,' -_./',''))) WHERE active;
CREATE INDEX catalog_search_variant_exact ON catalog_variants (lower(sku)) INCLUDE (product_id) WHERE active;
`)
	return err
}
