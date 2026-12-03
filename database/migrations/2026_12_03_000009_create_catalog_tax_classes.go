package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createCatalogTaxClasses(ctx context.Context) error {
	if err := schema.Create(ctx, "catalog_tax_classes", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Length(80).Unique()
		table.Text("description").Default("")
		table.Integer("basis_points")
		table.Boolean("active").Default(true)
		table.Check("catalog_tax_classes_rate", "basis_points BETWEEN 0 AND 10000")
	}); err != nil {
		return err
	}
	var rows []db.Values
	for _, rate := range []int{22, 10, 5, 4, 0} {
		rows = append(rows, db.Values{"name": fmt.Sprintf("IVA %d%% · IT", rate), "basis_points": rate * 100})
	}
	return db.Table("catalog_tax_classes").Insert(ctx, rows...)
}
