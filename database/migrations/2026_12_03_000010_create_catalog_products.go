package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCatalogProducts(ctx context.Context) error {
	if err := schema.Create(ctx, "catalog_products", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Length(120)
		table.String("model").Length(64).Unique()
		table.String("slug").Length(160).Unique()
		table.Text("description").Default("")
		table.BigInteger("price_cents").Default(0)
		table.Integer("stock").Default(0)
		table.Boolean("manage_stock").Default(true)
		table.String("status").Length(12).Default("draft")
		table.ForeignID("category_id").Nullable().References("catalog_categories", "id").RestrictOnDelete()
		table.ForeignID("brand_id").Nullable().References("catalog_brands", "id").RestrictOnDelete()
		table.ForeignID("tax_class_id").Nullable().References("catalog_tax_classes", "id").RestrictOnDelete()
		table.String("image_key").Length(2048).Nullable()
		table.String("seo_title").Length(120).Default("")
		table.String("seo_description").Length(320).Default("")
		table.Integer("minimum_quantity").Default(1)
		table.Integer("packs").Default(1)
		table.BigInteger("stock_revision").Default(0)
		table.BigInteger("revision").Default(0)
		table.Timestamps()
		table.Index("category_id")
		table.Index("brand_id")
		table.Index("tax_class_id")
		table.Index("status", "name", "id")
		table.Check("catalog_products_type_status", "status IN ('draft', 'published') AND (status = 'draft' OR tax_class_id IS NOT NULL)")
		table.Check("catalog_products_commercial", "price_cents BETWEEN 0 AND 999999999999 AND stock BETWEEN 0 AND 999999 AND minimum_quantity BETWEEN 1 AND 999999 AND packs BETWEEN 1 AND 999999 AND stock_revision >= 0 AND revision >= 0")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "catalog_products_translations", func(table *schema.Blueprint) {
		table.ForeignID("entity_id").References("catalog_products", "id").CascadeOnDelete()
		table.String("locale").Length(12)
		table.String("name").Length(120).Default("")
		table.Text("description").Default("")
		table.String("seo_title").Length(120).Default("")
		table.String("seo_description").Length(320).Default("")
		table.Primary("entity_id", "locale")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "catalog_product_images", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("product_id").References("catalog_products", "id").CascadeOnDelete()
		table.String("image_key").Length(2048)
		table.SmallInteger("position")
		table.Unique("product_id", "position")
		table.Check("catalog_product_images_position", "position BETWEEN 1 AND 12")
	})
}
