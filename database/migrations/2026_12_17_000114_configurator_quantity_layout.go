package migrations

import (
	"context"

	"go.laravel.com/db"
)

func configuratorQuantityLayout(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE shop_checkout_settings
		ADD COLUMN quantity_layout text NOT NULL DEFAULT 'swatches'
		CHECK (quantity_layout IN ('swatches', 'table'))`)
	return err
}
