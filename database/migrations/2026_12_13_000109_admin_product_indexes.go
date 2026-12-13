package migrations

import (
	"context"

	"go.laravel.com/db"
)

func adminProductIndexes(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE INDEX catalog_products_admin_name ON catalog_products(lower(name),id)`,
		`CREATE INDEX catalog_products_admin_search ON catalog_products USING gin(
			lower(name) gin_trgm_ops, lower(model) gin_trgm_ops, slug gin_trgm_ops)`,
		`CREATE INDEX catalog_products_translations_name_search ON catalog_products_translations USING gin(lower(name) gin_trgm_ops)`,
		`CREATE INDEX catalog_variants_inactive_sku_search ON catalog_variants USING gin(lower(sku) gin_trgm_ops) WHERE NOT active`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
