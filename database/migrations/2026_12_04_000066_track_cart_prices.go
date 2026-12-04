package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func trackCartPrices(ctx context.Context) error {
	return schema.Alter(ctx, "shop_cart_items", func(table *schema.Blueprint) {
		table.JSONB("price_observation").Nullable()
	})
}
