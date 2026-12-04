package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProductCategories(ctx context.Context) error {
	return schema.Create(ctx, "catalog_product_categories", func(t *schema.Blueprint) {
		t.ForeignID("product_id").References("catalog_products", "id").CascadeOnDelete()
		t.ForeignID("category_id").References("catalog_categories", "id").RestrictOnDelete()
		t.Primary("product_id", "category_id")
		t.Index("category_id", "product_id")
	})
}
