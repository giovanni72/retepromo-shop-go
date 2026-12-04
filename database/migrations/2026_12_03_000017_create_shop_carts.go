package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createShopCarts(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_carts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("customer_id").Nullable().References("customers", "id").CascadeOnDelete()
		table.Unique("customer_id")
		table.String("guest_token").Length(64).Nullable().Unique()
		table.BigInteger("revision").Default(0)
		table.Timestamp("updated_at")
		table.Check("shop_carts_owner", "num_nonnulls(customer_id, guest_token) = 1")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_cart_items", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("cart_id").References("shop_carts", "id").CascadeOnDelete()
		// Keep the label when an item disappears from the catalog.
		table.BigInteger("product_id")
		table.BigInteger("variant_id").Default(0)
		table.Integer("quantity")
		table.String("name").Length(120)
		table.String("code").Length(64)
		table.Unique("cart_id", "product_id", "variant_id")
		table.Check("shop_cart_items_quantity", "quantity BETWEEN 1 AND 999999")
	})
}
