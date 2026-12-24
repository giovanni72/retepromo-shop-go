package catalogimport

import (
	"app/support/catalog"
	"context"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"slices"
)

// SaveSupplierVariants runs inside the caller's transaction with the parent locked.
func SaveSupplierVariants(ctx context.Context, id int64, p Product) (int64, error) {
	if err := resolveNamedOptions(ctx, &p, nil); err != nil {
		return 0, err
	}
	if id == 0 {
		plan, err := planProduct(ctx, p, nil, true)
		if err != nil {
			return 0, err
		}
		return createProduct(ctx, plan)
	}
	ids, err := db.Table("catalog_product_options").WhereEq("product_id", id).OrderBy("position").Select("option_id").Get[int64](ctx)
	if err != nil {
		return 0, err
	}
	if !slices.Equal(ids, p.OptionIDs) {
		return 0, catalog.Invalid("variants", lang.Get(ctx, "The source options are invalid."))
	}
	for _, v := range p.Variants {
		form := catalog.VariantFields{SKU: v.SKU, Price: v.Price, ValueIDs: v.ValueIDs}
		if err := form.SaveVariant(ctx, id, 0, ids, true, v.Stock, true, true); err != nil {
			return 0, err
		}
	}
	return id, nil
}
