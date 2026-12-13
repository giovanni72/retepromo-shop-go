package migrations

import (
	"context"

	"go.laravel.com/db"
)

func catalogListingIndexes(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE EXTENSION IF NOT EXISTS pg_trgm`,
		`CREATE INDEX catalog_variants_active_price ON catalog_variants(product_id,price_cents) WHERE active`,
		`CREATE INDEX catalog_variants_active_sku_search ON catalog_variants USING gin(lower(sku) gin_trgm_ops) WHERE active`,
		`CREATE INDEX catalog_products_search ON catalog_products USING gin(lower(name || ' ' || model || ' ' || description) gin_trgm_ops)`,
		`CREATE INDEX catalog_products_category_photo ON catalog_products(category_id,id)
            WHERE media_id IS NOT NULL OR COALESCE(image_key,'') <> ''`,
		`CREATE INDEX catalog_products_listing ON catalog_products(status,lower(name),id)`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
