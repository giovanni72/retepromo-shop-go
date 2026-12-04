package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCheckoutSettings(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_checkout_settings", func(t *schema.Blueprint) {
		t.ID()
		t.Boolean("guest_enabled").Default(false)
		t.Check("shop_checkout_settings_singleton", "id = 1")
	}); err != nil {
		return err
	}
	if err := db.Table("shop_checkout_settings").Insert(ctx, db.Values{"id": 1}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "shop_checkout_countries", func(t *schema.Blueprint) {
		t.String("country").Length(2).Primary()
	}); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `INSERT INTO shop_checkout_countries (country)
  SELECT DISTINCT d.country FROM shop_checkout_destinations d JOIN shop_checkout_methods m ON m.id=d.method_id
  WHERE m.active AND m.kind IN ('courier','pickup')`)
	return err
}
