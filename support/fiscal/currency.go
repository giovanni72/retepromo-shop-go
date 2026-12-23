package fiscal

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/catalog"
)

var currencies = []string{"EUR", "USD", "GBP", "CHF", "CAD", "AUD", "NZD", "SEK", "NOK", "DKK", "PLN", "CZK", "RON"}

func Currencies() []string { return slices.Clone(currencies) }

func ValidCurrency(code string) bool { return slices.Contains(currencies, code) }

func (s Settings) CheckCurrency(ctx context.Context, entered string) error {
	if entered != "" && entered != s.Currency {
		return catalog.Invalid("currency", lang.Get(ctx, "The store currency changed. Reload the page and check the amounts again."))
	}
	return nil
}

func PriceModeLocked(ctx context.Context) (bool, error) {
	found, err := db.Table("catalog_products").Exists(ctx)
	if found || err != nil {
		return found, err
	}
	found, err = db.Table("print_lists").WhereRaw("guaranteed_cents > 0 OR EXISTS (SELECT FROM print_list_prices WHERE list_id=print_lists.id)").Exists(ctx)
	if found || err != nil {
		return found, err
	}
	return db.Table("print_combinations").WhereEq("template_prices", false).
		WhereRaw("(guaranteed_cents > 0 OR EXISTS (SELECT 1 FROM print_prices WHERE combination_id = print_combinations.id))").Exists(ctx)
}

func CurrencyLocked(ctx context.Context) (bool, error) {
	for _, query := range []*db.Query{
		db.Table("shop_orders"),
		db.Table("shop_order_drafts"),
		db.Table("shop_checkout_methods").WhereRaw("threshold_cents > 0 OR (fee_kind = 'fixed' AND fee_value > 0)"),
		db.Table("shop_coupons").WhereEq("kind", "fixed"),
	} {
		found, err := query.Exists(ctx)
		if found || err != nil {
			return found, err
		}
	}
	return PriceModeLocked(ctx)
}
