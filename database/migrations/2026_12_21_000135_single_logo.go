package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func singleLogo(ctx context.Context) error {
	return schema.Alter(ctx, "store_identity", func(t *schema.Blueprint) {
		t.DropColumn("dark_logo_media_id")
	})
}
