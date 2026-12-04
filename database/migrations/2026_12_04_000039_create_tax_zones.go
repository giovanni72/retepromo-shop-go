package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTaxZones(ctx context.Context) error {
	if err := schema.Create(ctx, "catalog_tax_zones", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Length(80).Unique()
		t.Text("description").Default("")
		t.Boolean("active").Default(true)
		t.BigInteger("revision").Default(1)
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "catalog_tax_zone_countries", func(t *schema.Blueprint) {
		t.String("country").Length(2).Primary()
		t.ForeignID("zone_id").References("catalog_tax_zones", "id").CascadeOnDelete()
		t.Index("zone_id")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "catalog_tax_zone_rules", func(t *schema.Blueprint) {
		t.ForeignID("zone_id").References("catalog_tax_zones", "id").CascadeOnDelete()
		t.ForeignID("class_id").References("catalog_tax_classes", "id").RestrictOnDelete()
		t.ForeignID("rate_id").References("catalog_tax_rates", "id").RestrictOnDelete()
		t.Primary("zone_id", "class_id")
		t.Index("class_id")
		t.Index("rate_id")
	})
}
