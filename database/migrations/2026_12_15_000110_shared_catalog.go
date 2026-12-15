package migrations

import (
	"context"
	"go.laravel.com/db"
)

func sharedCatalog(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE TABLE catalog_central_links (
 central_id bigint PRIMARY KEY CHECK (central_id > 0),
 product_id bigint NOT NULL UNIQUE REFERENCES catalog_products(id) ON DELETE CASCADE,
 baseline jsonb NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
 )`)
	return err
}
