package catalog

import (
	"context"

	"go.laravel.com/db"
)

func CheckVariantValues(ctx context.Context, optionIDs, valueIDs []int64) error {
	if len(optionIDs) == 0 || len(optionIDs) != len(valueIDs) {
		return Invalid("value_ids", "Scegli un valore per ogni opzione del prodotto.")
	}
	values, err := db.Table("catalog_option_values").WhereIn("id", valueIDs).SharedLock().Get[OptionValue](ctx)
	if err != nil {
		return err
	}
	owners := make(map[int64]int64, len(values))
	for _, value := range values {
		owners[value.ID] = value.OptionID
	}
	for i, id := range valueIDs {
		if owners[id] != optionIDs[i] {
			return Invalid("value_ids", "La combinazione contiene un valore estraneo a una delle opzioni.")
		}
	}
	return nil
}

func SaveVariantValues(ctx context.Context, variantID int64, valueIDs []int64) error {
	pivot := db.Table("catalog_variant_values")
	if _, err := pivot.WhereEq("variant_id", variantID).Delete(ctx); err != nil {
		return err
	}
	rows := make([]db.Values, len(valueIDs))
	for i, valueID := range valueIDs {
		rows[i] = db.Values{"variant_id": variantID, "value_id": valueID}
	}
	return pivot.Insert(ctx, rows...)
}
