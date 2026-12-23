package catalogimport

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"

	"app/support/catalog"
)

func resolveNamedOptions(ctx context.Context, product *Product, kinds []string) error {
	if len(product.NamedAxes) == 0 {
		return nil
	}
	if len(product.OptionIDs) != 0 || len(product.NamedAxes) > 3 || len(product.Variants) == 0 {
		return catalog.Invalid("option_ids", lang.Get(ctx, "The source options are invalid."))
	}
	options := db.Table("catalog_options")
	values := db.Table("catalog_option_values")
	labels := make([]map[string]int64, len(product.NamedAxes))
	for i, name := range product.NamedAxes {
		if err := checkAxisLabel(ctx, name); err != nil {
			return err
		}
		kind := catalog.OptionKind(name)
		if i < len(kinds) {
			kind = kinds[i]
		}
		optionID, err := findOrInsertLabel(ctx, options, db.Values{"name": name, "kind": kind}, name)
		if err != nil {
			return err
		}
		product.OptionIDs = append(product.OptionIDs, optionID)
		labels[i] = map[string]int64{}
	}
	for i := range product.Variants {
		variant := &product.Variants[i]
		if len(variant.ValueIDs) != 0 || len(variant.ValueNames) != len(labels) {
			return catalog.Invalid("value_ids", lang.Get(ctx, "The source combinations are invalid."))
		}
		for position, name := range variant.ValueNames {
			if err := checkAxisLabel(ctx, name); err != nil {
				return err
			}
			key := strings.ToLower(name)
			valueID, stored := labels[position][key]
			if !stored {
				optionID := product.OptionIDs[position]
				var err error
				valueID, err = findOrInsertLabel(ctx, values.WhereEq("option_id", optionID),
					db.Values{"option_id": optionID, "name": name}, name)
				if err != nil {
					return err
				}
				labels[position][key] = valueID
			}
			variant.ValueIDs = append(variant.ValueIDs, valueID)
		}
	}
	return nil
}

func checkAxisLabel(ctx context.Context, name string) error {
	var errors validation.Errors
	catalog.CheckText(&errors, "value_ids", name, 80, true, false)
	if len(errors) != 0 {
		return catalog.Invalid("value_ids", lang.Get(ctx, "A source option or value is invalid."))
	}
	return nil
}

func findOrInsertLabel(ctx context.Context, query *db.Query, values db.Values, name string) (int64, error) {
	if _, err := query.InsertOrIgnore(ctx, values); err != nil {
		return 0, err
	}
	return query.WhereRaw("lower(name) = lower(?)", name).SharedLock().Value[int64](ctx, "id")
}
