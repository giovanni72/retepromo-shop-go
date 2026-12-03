package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCustomerGroups(ctx context.Context) error {
	if err := schema.Create(ctx, "customer_groups", func(table *schema.Blueprint) {
		table.ID()
		table.String("name_it").Length(120)
		table.String("name_en").Length(120)
	}); err != nil {
		return err
	}
	return db.Table("customer_groups").Insert(ctx, db.Values{"name_it": "Clienti", "name_en": "Customers"})
}
