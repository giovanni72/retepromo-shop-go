package catalog

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/lang"
)

var ProductCategories = db.Table("catalog_product_categories")

func SecondaryCategories(ctx context.Context, id int64) ([]int64, error) {
	return ProductCategories.WhereEq("product_id", id).OrderBy("category_id").Pluck[int64](ctx, "category_id")
}

func SaveSecondaryCategories(ctx context.Context, id int64, primary *int64, selected *[]int64) error {
	if selected == nil {
		if primary == nil {
			return nil
		}
		_, err := ProductCategories.WhereEq("product_id", id).WhereEq("category_id", *primary).Delete(ctx)
		return err
	}
	if len(*selected) > 50 {
		return Invalid("category_ids", lang.Get(ctx, "You can assign up to 50 additional categories."))
	}
	unique := map[int64]bool{}
	ids := []int64{}
	for _, category := range *selected {
		if (primary != nil && category == *primary) || unique[category] {
			continue
		}
		ids = append(ids, category)
		unique[category] = true
	}
	found, err := db.Table("catalog_categories").WhereIn("id", ids).SharedLock().Pluck[int64](ctx, "id")
	if err != nil {
		return err
	}
	if len(found) != len(ids) {
		return Invalid("category_ids", lang.Get(ctx, "A selected category no longer exists."))
	}
	if _, err := ProductCategories.WhereEq("product_id", id).Delete(ctx); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	rows := make([]db.Values, 0, len(ids))
	for _, category := range ids {
		rows = append(rows, db.Values{"product_id": id, "category_id": category})
	}
	return ProductCategories.Insert(ctx, rows...)
}

func ProductsInCategories(query *db.Query, ids []int64) *db.Query {
	return query.WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereIn("category_id", ids).OrWhereGroup(func(q *db.Query) *db.Query {
			return q.WhereIn("id", ProductCategories.WhereIn("category_id", ids).Select("product_id"))
		})
	})
}
