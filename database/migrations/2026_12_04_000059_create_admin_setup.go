package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createAdminSetup(ctx context.Context) error {
	if err := schema.Create(ctx, "admin_setup", func(table *schema.Blueprint) {
		table.ID()
		table.Boolean("completed")
		table.String("token_digest").Length(64).Nullable()
		table.Timestamp("expires_at").Nullable()
		table.Check("admin_setup_singleton", "id = 1")
		table.Check("admin_setup_token_state", "(token_digest IS NULL) = (expires_at IS NULL) AND (NOT completed OR token_digest IS NULL)")
	}); err != nil {
		return err
	}
	completed, err := db.Table("users").WhereEq("is_admin", true).Exists(ctx)
	if err != nil {
		return err
	}
	return db.Table("admin_setup").Insert(ctx, db.Values{"id": 1, "completed": completed})
}
