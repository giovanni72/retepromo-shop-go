package migrations

import (
	"context"

	"go.laravel.com/db"
)

func centralBrands(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE catalog_central_brands (
 central_id bigint PRIMARY KEY CHECK (central_id > 0),
 brand_id bigint NOT NULL UNIQUE REFERENCES catalog_brands(id) ON DELETE CASCADE
 )`,
		`ALTER TABLE catalog_image_grants DROP CONSTRAINT catalog_image_grants_pkey,
 ALTER COLUMN product_id DROP NOT NULL,
 ADD COLUMN brand_id bigint REFERENCES catalog_central_brands(brand_id) ON DELETE CASCADE,
 ADD CHECK (num_nonnulls(product_id,brand_id)=1),
 ADD UNIQUE(digest,product_id), ADD UNIQUE(brand_id)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
