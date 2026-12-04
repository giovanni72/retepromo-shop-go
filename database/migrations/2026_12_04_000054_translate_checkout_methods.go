package migrations

import (
	"context"

	"go.laravel.com/db"
)

func translateCheckoutMethods(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE shop_checkout_methods
		ADD COLUMN name_en varchar(100) NOT NULL DEFAULT '',
		ADD COLUMN instructions_en varchar(2000) NOT NULL DEFAULT ''`)
	return err
}
