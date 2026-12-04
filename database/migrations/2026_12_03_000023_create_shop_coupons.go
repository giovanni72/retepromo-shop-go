package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createShopCoupons(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_carts", func(t *schema.Blueprint) { t.String("coupon_code").Length(40).Nullable() }); err != nil {
		return err
	}
	if err := schema.Create(ctx, "shop_coupons", func(t *schema.Blueprint) {
		t.ID()
		t.String("code").Length(40).Unique()
		t.String("kind").Length(10)
		t.BigInteger("value")
		t.Boolean("active").Default(false)
		t.Date("expires_on").Nullable()
		t.BigInteger("usage_limit").Nullable()
		t.BigInteger("revision").Default(0)
		t.Check("shop_coupons_value", "(kind = 'fixed' AND value BETWEEN 1 AND 999999999999) OR (kind = 'percent' AND value BETWEEN 1 AND 10000)")
		t.Check("shop_coupons_usage_limit", "usage_limit > 0")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "shop_coupon_uses", func(t *schema.Blueprint) {
		t.ForeignID("order_id").References("shop_orders", "id").RestrictOnDelete()
		t.Primary("order_id")
		t.ForeignID("coupon_id").References("shop_coupons", "id").RestrictOnDelete()
		t.Index("coupon_id")
	})
}
