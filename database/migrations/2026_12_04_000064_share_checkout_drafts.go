package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func shareCheckoutDrafts(ctx context.Context) error {
	return schema.Rename(ctx, "shop_guest_checkout_drafts", "shop_checkout_drafts")
}
