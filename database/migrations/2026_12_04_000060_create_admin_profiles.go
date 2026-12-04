package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createAdminProfiles(ctx context.Context) error {
	if err := schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("admin_locale").Length(2).Default("it")
		table.String("admin_avatar_version").Length(32).Nullable()
		table.Check("users_admin_locale_valid", "admin_locale IN ('it','en')")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "admin_avatars", func(table *schema.Blueprint) {
		table.ForeignID("user_id").References("users", "id").CascadeOnDelete()
		table.Primary("user_id")
		table.Binary("png")
		table.Check("admin_avatars_png_size", "octet_length(png) BETWEEN 1 AND 524288")
	})
}
