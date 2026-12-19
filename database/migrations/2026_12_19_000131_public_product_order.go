package migrations

import (
	"context"

	"go.laravel.com/db"
)

func publicProductOrder(ctx context.Context) error {
	_, err := db.Exec(ctx, `CREATE INDEX catalog_products_public_order
 ON catalog_products (status, sort_order, lower(name), id)`)
	return err
}
