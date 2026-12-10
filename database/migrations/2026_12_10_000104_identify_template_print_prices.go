package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func identifyTemplatePrintPrices(ctx context.Context) error {
	if err := schema.Alter(ctx, "print_combinations", func(t *schema.Blueprint) {
		t.Boolean("template_prices").Default(false)
	}); err != nil {
		return err
	}
	// Migration 000102 populated a new sequence with 122 template combinations before any merchant edits.
	_, err := db.Table("print_combinations").Where("id", "<=", 122).WhereEq("revision", 0).Update(ctx, db.Values{"template_prices": true})
	return err
}
