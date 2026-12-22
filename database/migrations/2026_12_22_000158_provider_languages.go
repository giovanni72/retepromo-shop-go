package migrations

import (
	"context"
	"go.laravel.com/db"
)

func providerLanguages(ctx context.Context) error {
	_, err := db.Exec(ctx, `ALTER TABLE shop_payment_attempts DROP CONSTRAINT shop_payment_checkout_locale, ADD CONSTRAINT shop_payment_checkout_locale CHECK(checkout_locale IN ('','it','en','fr','de','es'));
CREATE TABLE koala_translation_baselines(product_id bigint REFERENCES catalog_products ON DELETE CASCADE,locale varchar(5) NOT NULL,source text NOT NULL,source_id text NOT NULL,content jsonb NOT NULL, PRIMARY KEY(product_id,locale));`)
	return err
}
