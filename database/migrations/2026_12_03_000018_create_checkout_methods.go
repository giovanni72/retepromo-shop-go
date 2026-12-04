package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCheckoutMethods(ctx context.Context) error {
	if err := schema.Create(ctx, "shop_checkout_methods", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Length(100)
		t.String("kind").Length(16)
		t.Text("instructions").Default("")
		t.Boolean("active").Default(false)
		t.Integer("sort_order").Default(0)
		t.Integer("delivery_days").Nullable()
		t.String("fee_kind").Length(10)
		t.BigInteger("fee_value").Default(0)
		t.BigInteger("threshold_cents").Default(0)
		t.ForeignID("tax_class_id").Nullable().References("catalog_tax_classes", "id").RestrictOnDelete()
		t.Check("shop_checkout_methods_kind", "kind IN ('courier','pickup','bank_transfer','cash_on_delivery')")
		t.Check("shop_checkout_methods_fee", "(fee_kind = 'fixed' AND fee_value BETWEEN 0 AND 999999999999) OR (fee_kind = 'percent' AND fee_value BETWEEN 0 AND 10000)")
		t.Check("shop_checkout_methods_threshold", "threshold_cents BETWEEN 0 AND 999999999999")
		t.Check("shop_checkout_methods_delivery", "delivery_days BETWEEN 0 AND 365 AND kind IN ('courier','pickup') OR delivery_days IS NULL")
		t.Unique("kind", "name")
		t.Index("tax_class_id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_checkout_destinations", func(t *schema.Blueprint) {
		t.ForeignID("method_id").References("shop_checkout_methods", "id").CascadeOnDelete()
		t.String("country").Length(2)
		t.Primary("method_id", "country")
		t.Index("country")
	})
}
