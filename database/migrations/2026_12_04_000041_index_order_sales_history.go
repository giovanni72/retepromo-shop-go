package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func indexOrderSalesHistory(ctx context.Context) error {
	return schema.Alter(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.Index("created_at", "id")
		t.Index("display_status_id", "created_at")
	})
}
