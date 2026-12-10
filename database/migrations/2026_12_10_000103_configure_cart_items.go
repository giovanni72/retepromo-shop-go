package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func configureCartItems(ctx context.Context) error {
	return schema.Alter(ctx, "shop_cart_items", func(t *schema.Blueprint) {
		t.String("configuration_id").Length(64).Default("")
		t.JSONB("print_choices").Nullable()
		t.DropUnique("shop_cart_items_cart_id_product_id_variant_id_unique")
		t.Unique("cart_id", "product_id", "variant_id", "configuration_id")
	})
}
