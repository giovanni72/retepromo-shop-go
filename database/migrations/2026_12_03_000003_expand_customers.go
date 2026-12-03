package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func expandCustomers(ctx context.Context) error {
	return schema.Alter(ctx, "customers", func(table *schema.Blueprint) {
		table.String("customer_type").Length(12).Default("private")
		table.Boolean("active").Default(true)
		table.BigInteger("revision").Default(0)
		table.ForeignID("group_id").Default(1).References("customer_groups", "id").RestrictOnDelete()
		table.String("phone").Length(40).Nullable().Change()
		table.Check("customers_customer_type_check", "customer_type IN ('private', 'business')")
	})
}
