package catalog

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/lang"
)

var ProductCategories = db.Table("catalog_product_categories")

func CategoryIDs(ctx context.Context, id int64) ([]int64, error) {
	return ProductCategories.WhereEq("product_id", id).OrderBy("category_id").Pluck[int64](ctx, "category_id")
}

// CategorySet also accepts the old single-value input while clients migrate.
func CategorySet(ids []int64, legacy *int64) []int64 {
	ids = slices.Clone(ids)
	if legacy != nil {
		ids = append(ids, *legacy)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func ValidateCategories(ctx context.Context, ids []int64, published bool) error {
	ids = CategorySet(ids, nil)
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 1000 {
		return Invalid("category_ids", lang.Get(ctx, "You can assign up to 1000 categories."))
	}
	found, err := db.Table("catalog_categories").WhereIn("id", ids).SharedLock().Pluck[bool](ctx, "active")
	if err != nil {
		return err
	}
	if len(found) != len(ids) {
		return Invalid("category_ids", lang.Get(ctx, "A selected category no longer exists."))
	}
	if published && !slices.Contains(found, true) {
		return Invalid("category_ids", lang.Get(ctx, "Choose an existing, active entry for publication."))
	}
	return nil
}

// ReplaceCategoryIDs is called after validation while the product is locked.
func ReplaceCategoryIDs(ctx context.Context, id int64, ids []int64) error {
	if len(ids) == 0 {
		_, err := ProductCategories.WhereEq("product_id", id).Delete(ctx)
		return err
	}
	_, err := db.Exec(ctx, `WITH removed AS (
 DELETE FROM catalog_product_categories WHERE product_id=? AND NOT (category_id=ANY(?::bigint[]))
 )
 INSERT INTO catalog_product_categories(product_id,category_id)
 SELECT ?,category_id FROM unnest(?::bigint[]) AS selected(category_id)
 ON CONFLICT DO NOTHING`, id, ids, id, ids)
	return err
}

func ProductsInCategories(query *db.Query, ids []int64) *db.Query {
	return query.WhereIn("id", ProductCategories.WhereIn("category_id", ids).Select("product_id"))
}
