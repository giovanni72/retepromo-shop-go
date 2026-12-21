package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func shopFirstSteps(ctx context.Context) error {
	return schema.Create(ctx, "shop_first_steps", func(t *schema.Blueprint) {
		t.ForeignID("owner_id").Primary()
		t.Foreign("owner_id").References("users", "id").CascadeOnDelete()
		t.Boolean("assisted").Default(false)
		t.Boolean("welcomed").Default(false)
		t.Boolean("hidden").Default(false)
		t.Boolean("logo_skipped").Default(false)
		t.Boolean("taxes_verified").Default(false)
		t.BigInteger("demo_through").Default(0)
	})
}
