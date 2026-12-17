package migrations

import (
	"context"

	"go.laravel.com/db"
)

func productDetails(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE catalog_products
 ADD COLUMN ean varchar(20) NOT NULL DEFAULT '',
 ADD COLUMN location varchar(100) NOT NULL DEFAULT '',
 ADD COLUMN weight numeric(10,4) CHECK (weight BETWEEN 0 AND 999999.9999),
 ADD COLUMN sort_order integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
 ADD COLUMN best_seller boolean NOT NULL DEFAULT false,
 ADD COLUMN promo boolean NOT NULL DEFAULT false`)
	return err
}
