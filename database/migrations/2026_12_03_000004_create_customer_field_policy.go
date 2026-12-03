package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCustomerFieldPolicy(ctx context.Context) error {
	if err := schema.Create(ctx, "customer_field_policy", func(table *schema.Blueprint) {
		table.SmallInteger("id").Primary()
		table.BigInteger("revision").Default(0)
		table.JSONB("overrides")
		table.Check("customer_field_policy_singleton", "id = 1")
	}); err != nil {
		return err
	}
	return db.Table("customer_field_policy").Insert(ctx, db.Values{
		"id": 1, "overrides": db.JSON[map[string]any]{V: map[string]any{}},
	})
}
