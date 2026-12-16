package products

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/support/catalog"
)

type variantChange struct {
	catalog.VariantFields
	ID     int64 `json:"id"`
	Stock  *int  `json:"stock"`
	Active *bool `json:"active"`
	Remove bool  `json:"remove"`
}

func saveVariants(ctx context.Context, productID int64, axes []int64, changes []variantChange, manageStock, canReadMedia bool) error {
	ids := make([]int64, 0, len(changes))
	seen := map[int64]bool{}
	for _, row := range changes {
		if row.ID < 0 || seen[row.ID] || (row.ID == 0 && row.Remove) {
			return catalog.Invalid("variants", "Variante non valida o ripetuta.")
		}
		if row.ID > 0 {
			seen[row.ID] = true
			ids = append(ids, row.ID)
		}
	}
	owned := db.Table("catalog_variants").WhereEq("product_id", productID)
	if len(ids) > 0 {
		locked, err := owned.WhereIn("id", ids).OrderBy("id").LockForUpdate().Pluck[int64](ctx, "id")
		if err != nil {
			return err
		}
		if len(locked) != len(ids) {
			return catalog.Invalid("variants", "Una variante non appartiene più al prodotto. Ricarica la scheda.")
		}
	}
	// Remove rows first so the same SKU or combination can be reused.
	for i, row := range changes {
		if !row.Remove {
			continue
		}
		if row.Revision == nil {
			return catalog.Invalid("variants", "Ricarica la scheda prima di eliminare una variante.")
		}
		n, err := owned.WhereEq("id", row.ID).WhereEq("revision", *row.Revision).Delete(ctx)
		if err != nil {
			return err
		}
		if n != 1 {
			return catalog.Invalid(fmt.Sprintf("variants.%d.revision", i), "La variante è cambiata. Ricarica la scheda.")
		}
	}
	for i, row := range changes {
		if row.Remove {
			continue
		}
		prefix := fmt.Sprintf("variants.%d.", i)
		if row.Active == nil {
			return catalog.Invalid(prefix+"active", "Indica lo stato della variante.")
		}
		if manageStock && row.Stock == nil {
			return catalog.Invalid(prefix+"stock", "Inserisci una giacenza intera da 0 a 999999.")
		}
		stock := 0
		if row.Stock != nil {
			stock = *row.Stock
		}
		err := row.SaveVariant(ctx, productID, row.ID, axes, manageStock, stock, *row.Active, canReadMedia)
		var invalid *web.InputError
		if errors.As(err, &invalid) {
			for j := range invalid.Fields {
				invalid.Fields[j].Field = prefix + invalid.Fields[j].Field
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}
