package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAdminAssistedResets(ctx context.Context) error {
	return schema.Create(ctx, "admin_assisted_resets", func(table *schema.Blueprint) {
		table.ForeignID("user_id").Primary()
		table.Foreign("user_id").References("users", "id").CascadeOnDelete()
		table.String("digest").Length(64).Unique()
		table.BigInteger("access_version")
		table.Timestamp("expires_at")
	})
}
