package migrations

import (
	"context"

	"go.laravel.com/db"
)

func mockupPermissions(ctx context.Context) error {
	// Existing order editors could already manage and approve mockups.
	_, err := db.Exec(ctx, `
 UPDATE admin_roles SET permissions = permissions || '["mockups.manage","mockups.approve"]'::jsonb,
 revision=revision+1 WHERE permissions @> '["orders.write"]'::jsonb;
 INSERT INTO admin_roles(name,permissions) VALUES('Grafico','["mockups.manage","orders.read"]'::jsonb)
 ON CONFLICT (lower(name)) DO NOTHING;`)
	return err
}
