package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func describeTaxRates(ctx context.Context) error {
	return schema.Alter(ctx, "catalog_tax_rates", func(table *schema.Blueprint) {
		table.String("description").Length(500).Default("")
	})
}
