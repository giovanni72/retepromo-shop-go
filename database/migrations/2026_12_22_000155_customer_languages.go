package migrations

import (
	"context"
	"go.laravel.com/db"
)

func customerLanguages(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE customers ADD COLUMN preferred_locale varchar(12) NOT NULL DEFAULT '';
ALTER TABLE shop_checkout_methods ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}';
ALTER TABLE shop_order_statuses ADD COLUMN localized_text jsonb NOT NULL DEFAULT '{}';`)
	return err
}
