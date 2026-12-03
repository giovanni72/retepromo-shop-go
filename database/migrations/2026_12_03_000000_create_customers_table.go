package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCustomersTable(ctx context.Context) error {
	return schema.Create(ctx, "customers", func(table *schema.Blueprint) {
		table.ID()
		table.String("first_name").Length(100)
		table.String("last_name").Length(100)
		table.String("email").Unique()
		table.String("phone").Length(32).Nullable()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
	})
}
