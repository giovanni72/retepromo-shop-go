package adminaccess

import (
	"context"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"
	"app/support/catalog"
)

var productColumns = []string{
	"selection", "id", "image_key", "name", "model", "has_options", "category", "brand",
	"display_price", "variant_count", "print_code", "display_stock", "status", "updated_at",
}

// Existing preferences list only hidden columns. Store an explicit opt-in for this new column.
const showPrintCode = "show_print_code"

func savedProductColumns(ctx context.Context, userID int64) ([]string, error) {
	saved, err := Users.WhereEq("id", userID).Value[db.JSON[[]string]](ctx, "admin_product_hidden_columns")
	return saved.V, err
}

func HiddenProductColumns(ctx context.Context, userID int64, configurator bool) ([]string, error) {
	saved, err := savedProductColumns(ctx, userID)
	if err != nil {
		return nil, err
	}
	if i := slices.Index(saved, showPrintCode); i >= 0 {
		saved = slices.Delete(saved, i, i+1)
	} else if configurator {
		saved = append(saved, "print_code")
	}
	return saved, nil
}

func SaveProductColumns(ctx context.Context, user *models.User, hidden []string, configurator bool) error {
	if len(hidden) > len(productColumns) {
		return catalog.Invalid("hidden", lang.Get(ctx, "Select the columns to hide from the product list."))
	}
	requested := make(map[string]bool, len(hidden))
	for _, column := range hidden {
		if !slices.Contains(productColumns, column) || requested[column] || (column == "print_code" && !configurator) {
			return catalog.Invalid("hidden", lang.Get(ctx, "Select the columns to hide from the product list."))
		}
		requested[column] = true
	}
	showCode := !requested["print_code"]
	delete(requested, "print_code")
	hidden = slices.DeleteFunc(slices.Clone(productColumns), func(column string) bool { return !requested[column] })
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := LockActor(ctx, user, ProductsRead); err != nil {
			return err
		}
		if !configurator {
			saved, err := savedProductColumns(ctx, user.ID)
			if err != nil {
				return err
			}
			showCode = slices.Contains(saved, showPrintCode)
		}
		if showCode {
			hidden = append(hidden, showPrintCode)
		}
		_, err := Users.WhereEq("id", user.ID).Update(ctx, db.Values{"admin_product_hidden_columns": db.NewJSON(hidden)})
		return err
	})
}
