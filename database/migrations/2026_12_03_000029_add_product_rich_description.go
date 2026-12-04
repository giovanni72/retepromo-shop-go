package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addProductRichDescription(ctx context.Context) error {
	for _, table := range []string{"catalog_products", "catalog_products_translations"} {
		if err := schema.Alter(ctx, table, func(t *schema.Blueprint) {
			t.Boolean("description_rich").Default(false)
		}); err != nil {
			return err
		}
	}
	return nil
}
