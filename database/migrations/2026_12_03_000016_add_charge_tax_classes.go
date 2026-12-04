package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addChargeTaxClasses(ctx context.Context) error {
	return schema.Alter(ctx, "catalog_tax_settings", func(table *schema.Blueprint) {
		table.ForeignID("shipping_class_id").Nullable().References("catalog_tax_classes", "id").RestrictOnDelete()
		table.ForeignID("payment_class_id").Nullable().References("catalog_tax_classes", "id").RestrictOnDelete()
	})
}
