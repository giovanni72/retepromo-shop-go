package migrations

import (
	"context"
	"go.laravel.com/db"
)

func priceDisplay(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE catalog_tax_settings ADD COLUMN price_display varchar(12) NOT NULL DEFAULT 'inclusive' CHECK (price_display IN ('inclusive','exclusive','both'))`)
	return err
}
