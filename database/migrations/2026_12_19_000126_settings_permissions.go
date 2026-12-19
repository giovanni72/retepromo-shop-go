package migrations

import (
	"context"
	"go.laravel.com/db"
)

func settingsPermissions(ctx context.Context) error {
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["promotions.read", "shipping.read", "payment_methods.read", "integrations.read", "statuses.read", "registration.read"]'::jsonb, revision=revision+1 WHERE permissions @> '["settings.read"]'::jsonb`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["promotions.write", "shipping.write", "payment_methods.write", "integrations.write", "statuses.write", "registration.write"]'::jsonb, revision=revision+1 WHERE permissions @> '["settings.write"]'::jsonb`); err != nil {
		return err
	}
	return nil
}
