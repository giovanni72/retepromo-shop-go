package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCatalogCategories(ctx context.Context) error {
	return schema.Create(ctx, "catalog_categories", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Length(120)
		table.String("slug").Length(160).Unique()
		table.Text("description").Default("")
		table.ForeignID("parent_id").Nullable().References("catalog_categories", "id").RestrictOnDelete()
		table.Integer("sort_order").Default(0)
		table.Boolean("active").Default(true)
		table.Check("catalog_categories_parent", "parent_id <> id")
	})
}
