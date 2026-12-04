package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func preservePaymentPresentation(ctx context.Context) error {
	return schema.Alter(ctx, "shop_payment_attempts", func(table *schema.Blueprint) {
		table.String("presentation").Length(12).Default("hosted")
		table.Check("shop_payment_presentation_allowed", "presentation IN ('hosted', 'elements')")
	})
}
