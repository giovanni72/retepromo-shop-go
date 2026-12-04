package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func preservePaymentLocale(ctx context.Context) error {
	return schema.Alter(ctx, "shop_payment_attempts", func(table *schema.Blueprint) {
		table.String("checkout_locale").Length(2).Default("")
		table.Check("shop_payment_checkout_locale", "checkout_locale IN ('', 'it', 'en')")
	})
}
