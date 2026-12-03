package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCatalogOptions(ctx context.Context) error {
	if err := schema.Create(ctx, "catalog_options", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Length(80)
		table.Integer("sort_order").Default(0)
		table.Check("catalog_options_sort_order", "sort_order BETWEEN 0 AND 9999")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "catalog_option_values", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("option_id").References("catalog_options", "id").CascadeOnDelete()
		table.String("name").Length(80)
		table.Integer("sort_order").Default(0)
		table.Check("catalog_option_values_sort_order", "sort_order BETWEEN 0 AND 9999")
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, "CREATE UNIQUE INDEX catalog_options_unique_name ON catalog_options (lower(name))"); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "CREATE UNIQUE INDEX catalog_option_values_unique_name ON catalog_option_values (option_id, lower(name))")
	return err
}
