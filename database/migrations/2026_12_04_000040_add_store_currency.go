package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addStoreCurrency(ctx context.Context) error {
	return schema.Alter(ctx, "catalog_tax_settings", func(t *schema.Blueprint) {
		t.String("currency").Length(3).Default("EUR")
		t.Check("catalog_tax_settings_currency", "currency IN ('EUR','USD','GBP','CHF','CAD','AUD','NZD','SEK','NOK','DKK','PLN','CZK','RON')")
	})
}
