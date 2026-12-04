package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func configureCustomerGroups(ctx context.Context) error {
	if err := schema.Alter(ctx, "customer_groups", func(t *schema.Blueprint) {
		t.Boolean("quantity_discounts_enabled").Default(true)
		t.Boolean("quantity_discounts_for_guests").Default(false)
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "shop_checkout_settings", func(t *schema.Blueprint) {
		t.ForeignID("default_customer_group_id").Default(1).References("customer_groups", "id").RestrictOnDelete()
		t.BigInteger("customer_group_revision").Default(0)
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "customers", func(t *schema.Blueprint) {
		t.Index("group_id")
	}); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `UPDATE customer_groups SET quantity_discounts_enabled = EXISTS (
		SELECT 1 FROM customer_group_quantity_tiers WHERE group_id = customer_groups.id)`); err != nil {
		return err
	}
	for _, statement := range []string{
		`UPDATE customer_groups SET quantity_discounts_for_guests = true
			WHERE id = (SELECT guest_group_id FROM shop_checkout_settings WHERE id = 1)`,
		`ALTER TABLE customers ALTER COLUMN group_id DROP DEFAULT`,
		`CREATE FUNCTION assign_default_customer_group() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.group_id IS NULL THEN
				SELECT default_customer_group_id INTO NEW.group_id FROM shop_checkout_settings WHERE id = 1 FOR SHARE;
			END IF;
			RETURN NEW;
		END; $$`,
		`CREATE TRIGGER assign_default_customer_group BEFORE INSERT ON customers
			FOR EACH ROW EXECUTE FUNCTION assign_default_customer_group()`,
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}
