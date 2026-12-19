package migrations

import (
	"context"
	"go.laravel.com/db"
)

func catalogPermissions(ctx context.Context) error {
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["products.create", "products.import", "products.bulk", "products.delete"]'::jsonb, revision=revision+1 WHERE permissions @> '["products.write"]'::jsonb`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["groups.read"]'::jsonb, revision=revision+1 WHERE permissions @> '["customers.read"]'::jsonb`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["groups.write", "customers.create", "customers.recovery"]'::jsonb, revision=revision+1 WHERE permissions @> '["customers.write"]'::jsonb`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["media.purge"]'::jsonb, revision=revision+1 WHERE permissions @> '["media.write"]'::jsonb`); err != nil {
		return err
	}
	return nil
}
