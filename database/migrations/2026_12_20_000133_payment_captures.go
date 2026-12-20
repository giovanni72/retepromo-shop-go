package migrations

import (
	"context"
	"go.laravel.com/schema"
)

func paymentCaptures(ctx context.Context) error {
	return schema.Alter(ctx, "shop_payment_attempts", func(t *schema.Blueprint) {
		t.Timestamp("capture_requested_at").Nullable()
		t.String("pending_capture_id").Length(180).Nullable()
	})
}
