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
	blocked := db.Table("shop_selling_prices").WhereEq("product_id", id).WhereEq("blocked", true)
	if variable {
		blocked = blocked.WhereIn("variant_id", db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("active", true).Select("id"))
	}
	if hold, err := blocked.Exists(ctx); err != nil {
		return err
	} else if hold {
		return Invalid("status", "Verifica il prezzo del fornitore prima di ripubblicare.")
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

// Supplier pricing and availability must go through the selection and
// approval screens, even when a draft is edited through the normal editor.
func LinkedOffer(ctx context.Context, id int64) (bool, error) {
	t, ok := tenancy.Current(ctx)
	if !ok || t.ID == "single" || id == 0 {
		return false, nil
	}
	return db.Table("shop_offers").WhereEq("product_id", id).Exists(ctx)
}

func CheckOfferEdit(ctx context.Context, id int64, variable, wasVariable, manage bool, price int64) error {
	linked, err := LinkedOffer(ctx, id)
	if err != nil || !linked {
		return err
	}
	if manage || variable != wasVariable {
		return Invalid("manage_stock", "Scollega il prodotto prima di modificare la gestione della giacenza o il tipo.")
	}
	if !variable {
		current, err := db.Table("catalog_products").WhereEq("id", id).Value[int64](ctx, "price_cents")
		if err != nil {
			return err
		}
		if price != current {
			return Invalid("price", "Imposta il prezzo fisso dal catalogo fornitori.")
		}
	}
	return nil
}
