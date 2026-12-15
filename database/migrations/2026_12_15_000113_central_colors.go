package migrations

import (
	"context"

	"go.laravel.com/db"
)

func centralColors(ctx context.Context) error {
	for _, statement := range []string{
		`ALTER TABLE catalog_brand_colors ADD COLUMN from_central boolean NOT NULL DEFAULT false`,
		`ALTER TABLE catalog_image_grants DROP CONSTRAINT catalog_image_grants_check,
 ADD COLUMN color_id bigint UNIQUE REFERENCES catalog_brand_colors(id) ON DELETE CASCADE,
 ADD CHECK (num_nonnulls(product_id,brand_id,color_id)=1)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
