package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGuestCheckoutDrafts(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_orders", func(t *schema.Blueprint) {
		t.String("guest_token").Length(64).Nullable()
		t.Index("guest_token", "id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_guest_checkout_drafts", func(t *schema.Blueprint) {
		t.BigInteger("cart_id").Primary()
		t.Foreign("cart_id").References("shop_carts", "id").CascadeOnDelete()
		t.JSONB("details")
	})
}
