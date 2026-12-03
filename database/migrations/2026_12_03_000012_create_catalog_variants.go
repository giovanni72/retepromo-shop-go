package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCatalogVariants(ctx context.Context) error {
	if err := schema.Create(ctx, "catalog_product_options", func(table *schema.Blueprint) {
		table.ForeignID("product_id").References("catalog_products", "id").CascadeOnDelete()
		table.ForeignID("option_id").References("catalog_options", "id").RestrictOnDelete()
		table.SmallInteger("position")
		table.Primary("product_id", "position")
		table.Unique("product_id", "option_id")
		table.Index("option_id")
		table.Check("catalog_product_options_position", "position BETWEEN 1 AND 3")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "catalog_variants", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").References("catalog_products", "id").CascadeOnDelete()
		table.JSONB("value_ids")
		table.String("sku").Length(64).Unique()
		table.BigInteger("price_cents")
		table.Integer("stock").Default(0)
		table.Boolean("active").Default(true)
		table.String("image_key").Length(2048).Nullable()
		table.BigInteger("stock_revision").Default(0)
		table.BigInteger("revision").Default(0)
		table.Timestamps()
		table.Unique("product_id", "value_ids").Name("catalog_variants_unique_values")
		table.Index("product_id", "active")
		table.Check("catalog_variants_values", "jsonb_typeof(value_ids) = 'array' AND jsonb_array_length(value_ids) BETWEEN 1 AND 3")
		table.Check("catalog_variants_commercial", "price_cents BETWEEN 0 AND 999999999999 AND stock BETWEEN 0 AND 999999 AND stock_revision >= 0 AND revision >= 0")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "catalog_variant_values", func(table *schema.Blueprint) {
		table.ForeignID("variant_id").References("catalog_variants", "id").CascadeOnDelete()
		table.ForeignID("value_id").References("catalog_option_values", "id").RestrictOnDelete()
		table.Primary("variant_id", "value_id")
		table.Index("value_id")
	})
}
