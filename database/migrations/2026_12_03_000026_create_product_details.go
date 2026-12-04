package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createProductDetails(ctx context.Context) error {
	for _, table := range []string{"catalog_attribute_groups", "catalog_attributes"} {
		if err := schema.Create(ctx, table, func(t *schema.Blueprint) {
			t.ID()
			t.String("name").Length(120)
			t.String("name_en").Length(120).Default("")
			t.Integer("sort_order").Default(0)
			if table == "catalog_attributes" {
				t.ForeignID("group_id").References("catalog_attribute_groups", "id").RestrictOnDelete()
				t.Unique("group_id", "name")
			} else {
				t.Unique("name")
			}
		}); err != nil {
			return err
		}
	}
	if err := schema.Create(ctx, "catalog_product_attributes", func(t *schema.Blueprint) {
		t.ForeignID("product_id").References("catalog_products", "id").CascadeOnDelete()
		t.ForeignID("attribute_id").References("catalog_attributes", "id").RestrictOnDelete()
		t.String("value").Length(500)
		t.String("value_en").Length(500).Default("")
		t.Integer("position")
		t.Primary("product_id", "attribute_id")
		t.Index("attribute_id")
		t.Check("catalog_product_attributes_position", "position BETWEEN 1 AND 100")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "catalog_products", func(t *schema.Blueprint) {
		t.String("related_mode").Length(10).Default("none")
		t.Check("catalog_products_related_mode", "related_mode IN ('none','category','brand','either')")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "catalog_related_products", func(t *schema.Blueprint) {
		t.ForeignID("product_id").References("catalog_products", "id").CascadeOnDelete()
		t.ForeignID("related_id").References("catalog_products", "id").CascadeOnDelete()
		t.Integer("position")
		t.Primary("product_id", "related_id")
		t.Unique("product_id", "position")
		t.Index("related_id")
		t.Check("catalog_related_products_distinct", "product_id <> related_id")
		t.Check("catalog_related_products_position", "position BETWEEN 1 AND 12")
	})
}
