package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func linkCartCoupons(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_carts", func(t *schema.Blueprint) {
		t.ForeignID("coupon_id").Nullable().References("shop_coupons", "id").RestrictOnDelete()
		t.Index("coupon_id")
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		`UPDATE shop_carts AS cart SET coupon_id = coupon.id
		  FROM shop_coupons AS coupon WHERE cart.coupon_code = coupon.code`,
		`CREATE FUNCTION bind_legacy_cart_coupon() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF TG_OP = 'UPDATE' THEN
				IF NEW.coupon_id IS DISTINCT FROM OLD.coupon_id OR NEW.coupon_code IS NOT DISTINCT FROM OLD.coupon_code THEN
					RETURN NEW;
				END IF;
			ELSIF NEW.coupon_id IS NOT NULL THEN
				RETURN NEW;
			END IF;
			NEW.coupon_id := (SELECT id FROM shop_coupons WHERE code = NEW.coupon_code);
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER bind_legacy_cart_coupon BEFORE INSERT OR UPDATE OF coupon_code, coupon_id ON shop_carts
			FOR EACH ROW EXECUTE FUNCTION bind_legacy_cart_coupon()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
