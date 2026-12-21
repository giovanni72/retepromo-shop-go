package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func darkLogo(ctx context.Context) error {
	return schema.Alter(ctx, "store_identity", func(t *schema.Blueprint) {
		t.ForeignID("dark_logo_media_id").Nullable().References("media_files", "id").RestrictOnDelete()
	})
}
