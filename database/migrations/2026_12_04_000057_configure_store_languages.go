package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func configureStoreLanguages(ctx context.Context) error {
	return schema.Alter(ctx, "store_identity", func(t *schema.Blueprint) {
		t.String("primary_locale").Length(2).Default("it")
		t.Boolean("italian_enabled").Default(true)
		t.Boolean("english_enabled").Default(true)
		t.Boolean("italian_prefix_published").Default(false)
		t.Boolean("english_prefix_published").Default(true)
		t.BigInteger("locale_revision").Default(0)
		t.Check("store_identity_primary_locale_enabled",
			"(primary_locale = 'it' AND italian_enabled) OR (primary_locale = 'en' AND english_enabled)")
	})
}
