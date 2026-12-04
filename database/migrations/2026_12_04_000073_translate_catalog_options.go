package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func translateCatalogOptions(ctx context.Context) error {
	for _, name := range []string{"catalog_options", "catalog_option_values"} {
		if err := schema.Alter(ctx, name, func(table *schema.Blueprint) {
			table.String("name_en").Length(80).Default("")
		}); err != nil {
			return err
		}
	}
	return nil
}
