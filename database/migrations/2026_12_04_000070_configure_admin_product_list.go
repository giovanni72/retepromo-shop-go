package migrations

import (
	"context"

	"go.laravel.com/db"
)

func configureAdminProductList(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE users ADD COLUMN admin_product_hidden_columns jsonb NOT NULL DEFAULT '[]'::jsonb
		CHECK (jsonb_typeof(admin_product_hidden_columns) = 'array')`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE INDEX operation_events_product_changes
		ON operation_events (resource_key, created_at DESC, id DESC)
		WHERE area='catalog' AND resource IN ('catalog_products','catalog_products_translations')`)
	return err
}
