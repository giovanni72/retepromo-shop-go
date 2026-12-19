package migrations

import (
	"context"
	"go.laravel.com/db"
)

func orderPermissions(ctx context.Context) error {
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["payments.read"]'::jsonb, revision=revision+1 WHERE permissions @> '["orders.read"]'::jsonb`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE admin_roles SET permissions = permissions || '["orders.status", "payments.manage", "payments.refund", "payments.collect"]'::jsonb, revision=revision+1 WHERE permissions @> '["orders.write"]'::jsonb`); err != nil {
		return err
	}
	return nil
}
