package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func configureCatalogTaxes(ctx context.Context) error {
	if err := schema.Create(ctx, "catalog_tax_rates", func(t *schema.Blueprint) {
		t.ID()
		t.String("name").Length(80).Unique()
		t.Integer("basis_points")
		t.Boolean("active").Default(true)
		t.Check("catalog_tax_rates_percentage", "basis_points BETWEEN 0 AND 10000")
	}); err != nil {
		return err
	}
	if err := schema.Alter(ctx, "catalog_tax_classes", func(t *schema.Blueprint) {
		t.ForeignID("rate_id").Nullable().References("catalog_tax_rates", "id").RestrictOnDelete()
		t.Index("rate_id")
	}); err != nil {
		return err
	}
	for _, statement := range []string{
		"INSERT INTO catalog_tax_rates (name,basis_points) SELECT name,basis_points FROM catalog_tax_classes",
		"UPDATE catalog_tax_classes c SET rate_id = r.id FROM catalog_tax_rates r WHERE r.name = c.name",
		"ALTER TABLE catalog_tax_classes ALTER COLUMN rate_id SET NOT NULL, DROP COLUMN basis_points",
	} {
		if _, err := db.Exec(ctx, statement); err != nil {
			return err
		}
	}
	if err := schema.Create(ctx, "catalog_tax_rules", func(t *schema.Blueprint) {
		t.ID()
		t.String("country").Length(2)
		t.ForeignID("class_id").References("catalog_tax_classes", "id").RestrictOnDelete()
		t.ForeignID("rate_id").References("catalog_tax_rates", "id").RestrictOnDelete()
		t.Unique("class_id", "country")
		t.Index("country")
		t.Index("rate_id")
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "catalog_tax_settings", func(t *schema.Blueprint) {
		t.ID()
		t.String("country").Length(2)
		t.String("price_mode").Length(12)
		t.ForeignID("default_class_id").Nullable().References("catalog_tax_classes", "id").RestrictOnDelete()
		t.Check("catalog_tax_settings_singleton", "id = 1")
		t.Check("catalog_tax_settings_mode", "price_mode IN ('inclusive', 'exclusive')")
	}); err != nil {
		return err
	}
	return db.Table("catalog_tax_settings").Insert(ctx, db.Values{"id": 1, "country": "IT", "price_mode": "inclusive"})
}
