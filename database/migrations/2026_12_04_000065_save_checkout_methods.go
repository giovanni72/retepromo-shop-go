package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func saveCheckoutMethods(ctx context.Context) error {
	return schema.Alter(ctx, "shop_checkout_drafts", func(table *schema.Blueprint) {
		table.ForeignID("shipping_method_id").Nullable().References("shop_checkout_methods", "id").NullOnDelete()
		table.ForeignID("payment_method_id").Nullable().References("shop_checkout_methods", "id").NullOnDelete()
		table.Index("shipping_method_id")
		table.Index("payment_method_id")
	})
}
