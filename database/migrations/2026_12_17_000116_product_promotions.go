package migrations

import (
	"context"

	"go.laravel.com/db"
)

func productPromotions(ctx context.Context) error {
	if _, err := db.Exec(ctx, `ALTER TABLE catalog_products
 ADD COLUMN promotion_mode text NOT NULL DEFAULT 'fixed',
 ADD COLUMN promotion_enabled boolean NOT NULL DEFAULT false,
 ADD COLUMN promotion_value bigint NOT NULL DEFAULT 0,
 ADD COLUMN promotion_from text NOT NULL DEFAULT '',
 ADD COLUMN promotion_to text NOT NULL DEFAULT '',
 ADD COLUMN promotion_stack boolean NOT NULL DEFAULT false,
 ADD COLUMN promotion_badge boolean NOT NULL DEFAULT true,
 ADD CHECK (promotion_mode IN ('fixed','percent','variant') AND promotion_value BETWEEN 0 AND 999999999999 AND (promotion_mode <> 'percent' OR promotion_value < 10000)),
 ADD CHECK (promotion_to='' OR promotion_from <= promotion_to)`); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `ALTER TABLE catalog_variants ADD COLUMN special_cents bigint CHECK (special_cents BETWEEN 1 AND 999999999999)`)
	return err
}
