package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCatalogBrands(ctx context.Context) error {
	return schema.Create(ctx, "catalog_brands", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Length(120)
		table.String("slug").Length(160).Unique()
		table.Text("description").Default("")
		table.Integer("sort_order").Default(0)
		table.Boolean("active").Default(true)
		table.String("logo_key").Length(2048).Nullable()
	})
}
