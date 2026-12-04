package adminaccess

import (
	"context"
	"slices"

	"go.laravel.com/db"

	"app/models"
	"app/support/catalog"
)

var productColumns = []string{
	"selection", "id", "image_key", "name", "model", "has_options", "category", "brand",
	"display_price", "variant_count", "display_stock", "status", "updated_at",
}

func HiddenProductColumns(ctx context.Context, userID int64) ([]string, error) {
	saved, err := Users.WhereEq("id", userID).Value[db.JSON[[]string]](ctx, "admin_product_hidden_columns")
	return saved.V, err
}

func SaveProductColumns(ctx context.Context, user *models.User, hidden []string) error {
	if len(hidden) > len(productColumns) {
		return catalog.Invalid("hidden", "Scegli le colonne da nascondere tra quelle della lista prodotti.")
	}
	requested := make(map[string]bool, len(hidden))
	for _, column := range hidden {
		if !slices.Contains(productColumns, column) || requested[column] {
			return catalog.Invalid("hidden", "Scegli le colonne da nascondere tra quelle della lista prodotti.")
		}
		requested[column] = true
	}
	hidden = slices.DeleteFunc(slices.Clone(productColumns), func(column string) bool { return !requested[column] })
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := LockActor(ctx, user, ProductsRead); err != nil {
			return err
		}
		_, err := Users.WhereEq("id", user.ID).Update(ctx, db.Values{"admin_product_hidden_columns": db.NewJSON(hidden)})
		return err
	})
}
