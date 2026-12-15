package migrations

import (
	"context"
	"go.laravel.com/db"
)

func catalogImageGrants(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE catalog_image_grants (
 digest text NOT NULL CHECK(digest ~ '^[0-9a-f]{64}$'),
 product_id bigint NOT NULL REFERENCES catalog_central_links(product_id) ON DELETE CASCADE,
 PRIMARY KEY(digest,product_id)
 )`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `CREATE INDEX catalog_image_grants_product ON catalog_image_grants(product_id)`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `INSERT INTO catalog_image_grants (digest,product_id)
 SELECT DISTINCT split_part(url, '/', 4),product_id FROM catalog_central_links
 CROSS JOIN LATERAL (
 SELECT baseline->>'image_key' AS url
 UNION ALL SELECT jsonb_array_elements_text(NULLIF(baseline->'gallery','null'))
 UNION ALL SELECT v->>'image_key' FROM jsonb_array_elements(NULLIF(baseline->'variants','null')) v
 ) photos WHERE url ~ '^/catalog-shared/v1/[0-9a-f]{64}/original$'`)
	return err
}
