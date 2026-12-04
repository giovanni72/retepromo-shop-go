package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addStorefrontControls(ctx context.Context) error {
	return schema.Alter(ctx, "store_identity", func(t *schema.Blueprint) {
		t.Boolean("indexing_enabled").Default(false)
		t.Boolean("maintenance_enabled").Default(false)
	})
}
