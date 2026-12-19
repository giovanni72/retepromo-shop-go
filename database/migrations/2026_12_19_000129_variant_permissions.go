package migrations

import (
	"context"

	"go.laravel.com/db"
)

func variantPermissions(ctx context.Context) error {
	_, err := db.Exec(ctx, `UPDATE admin_roles
 SET permissions = permissions || CASE WHEN permissions @> '["products.write"]'::jsonb
 THEN '["products.promotions","variants.create","variants.delete"]'::jsonb
 ELSE '["products.promotions","variants.create"]'::jsonb END,
 revision=revision+1
 WHERE permissions @> '["products.write"]'::jsonb OR permissions @> '["products.create"]'::jsonb`)
	return err
}
