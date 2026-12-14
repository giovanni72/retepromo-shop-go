package catalog

import (
	"context"
	"database/sql"
	"errors"

	"app/support/tenancy"
	"go.laravel.com/db"
)

// Check both the single and bulk publication paths. Supplier costs never
// substitute for a missing retail price.
func CheckOfferPublication(ctx context.Context, id int64, variable bool, price int64) error {
	t, ok := tenancy.Current(ctx)
	if !ok || t.ID == "single" || id == 0 {
		return nil
	}
	offer, err := db.Table("shop_offers").WhereEq("product_id", id).First[struct{ Enabled, Retired bool }](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if !offer.Enabled || offer.Retired {
		return Invalid("status", "Offerta esclusa o ritirata dal fornitore.")
	}
	missing := price <= 0
	if variable {
		missing, err = db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("active", true).WhereEq("price_cents", 0).Exists(ctx)
		if err != nil {
			return err
		}
	}
	if missing {
		return Invalid("status", "Imposta un prezzo di vendita positivo per ogni articolo attivo.")
	}
	return nil
}
