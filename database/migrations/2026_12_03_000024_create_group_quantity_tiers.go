package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createGroupQuantityTiers(ctx context.Context) error {
	if err := schema.Alter(ctx, "shop_checkout_settings", func(t *schema.Blueprint) {
		t.ForeignID("guest_group_id").Nullable().References("customer_groups", "id").RestrictOnDelete()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "customer_group_quantity_tiers", func(t *schema.Blueprint) {
		t.ForeignID("group_id").References("customer_groups", "id").CascadeOnDelete()
		t.Integer("minimum_quantity")
		t.Integer("basis_points")
		t.Primary("group_id", "minimum_quantity")
		t.Check("customer_group_tiers_amount", "minimum_quantity BETWEEN 1 AND 999999 AND basis_points BETWEEN 1 AND 10000")
	})
}
