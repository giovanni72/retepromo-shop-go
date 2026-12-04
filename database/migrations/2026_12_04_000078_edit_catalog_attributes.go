package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func editCatalogAttributes(ctx context.Context) error {
	for _, table := range []string{"catalog_attribute_groups", "catalog_attributes"} {
		if err := schema.Alter(ctx, table, func(t *schema.Blueprint) {
			t.BigInteger("revision").Default(0)
		}); err != nil {
			return err
		}
	}
	_, err := db.Exec(ctx, `ALTER TABLE catalog_product_attributes
		DROP CONSTRAINT catalog_product_attributes_position,
		ADD CONSTRAINT catalog_product_attributes_position CHECK (position BETWEEN 0 AND 999999)`)
	return err
}
