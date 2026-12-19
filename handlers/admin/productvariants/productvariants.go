package productvariants

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/operationlog"
)

var variants = db.Table("catalog_variants")

type variantForm struct {
	catalog.VariantFields
	Stock                int    `json:"stock"`
	Active               bool   `json:"active"`
	ProductStockRevision *int64 `json:"product_stock_revision"`
	Currency             string `json:"currency"`
	PriceMode            string `json:"price_mode"`
	Native               bool   `json:"native"`
	Action               string `json:"editor_action"`
	ImageSearch          string `json:"image_search"`
}

func Store(r *web.Request) *web.Response { return save(r, 0) }

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("variant")
	if err != nil {
		return web.Fail(err)
	}
	if id <= 0 {
		return web.Abort(404)
	}
	return save(r, id)
}

func save(r *web.Request, variantID int64) *web.Response {
	productID, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	var form variantForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if form.Native && form.Action != "" {
		return renderEditor(r, productID, variantID, &form, nil)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite)
		if err != nil {
			return err
		}
		if (variantID == 0 && !role.Has(adminaccess.VariantsCreate)) ||
			(form.SpecialPrice.Present && !role.Has(adminaccess.ProductsPromotions)) {
			return auth.Allow(false)
		}
		settings, err := fiscal.SettingsTable.SharedLock().Find[fiscal.Settings](ctx, 1)
		if err != nil {
			return err
		}
		if err := settings.CheckCurrency(form.Currency); err != nil {
			return err
		}
		if form.Native && form.Currency == "" {
			return catalog.Invalid("currency", "Ricarica la scheda per verificare la valuta del negozio.")
		}
		if (form.Native || form.PriceMode != "") && form.PriceMode != settings.PriceMode {
			return catalog.Invalid("price_mode", "La modalità IVA dei prezzi è cambiata. Ricarica la scheda e ricontrolla l’importo.")
		}
		product, err := catalog.ProductForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		if (form.Native && form.ProductStockRevision == nil) ||
			(form.ProductStockRevision != nil && *form.ProductStockRevision != product.StockRevision) {
			return catalog.Invalid("revision", "La gestione della giacenza del prodotto è cambiata. Ricarica la pagina prima di riprovare.")
		}
		axes, err := catalog.OptionIDs(ctx, productID)
		if err != nil {
			return err
		}
		if err := form.SaveVariant(ctx, productID, variantID, axes, product.ManageStock, form.Stock, form.Active, role.Has(adminaccess.MediaRead)); err != nil {
			return err
		}
		return touchProduct(ctx, product)
	})
	if err != nil {
		var invalid *web.InputError
		if form.Native && errors.As(err, &invalid) {
			return renderEditor(r, productID, variantID, &form, invalid.Fields)
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Variante salvata.")
	return redirectToVariants(r, productID)
}

func Destroy(r *web.Request) *web.Response {
	productID, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	id, err := r.PathInt("variant")
	if err != nil {
		return web.Fail(err)
	}
	var form struct {
		Confirm  bool   `json:"confirm"`
		Revision *int64 `json:"revision"`
	}
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	if !form.Confirm || form.Revision == nil {
		return web.Invalid("confirm", "Conferma l’eliminazione della variante.")
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.VariantsDelete); err != nil {
			return err
		}
		product, err := catalog.ProductForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		owned := variants.WhereEq("product_id", productID).WhereEq("id", id)
		count, err := owned.WhereEq("revision", *form.Revision).Delete(ctx)
		if err != nil {
			return err
		}
		if count == 0 {
			return catalog.Invalid("confirm", "La variante è già stata rimossa o modificata. Ricarica la pagina.")
		}
		return touchProduct(ctx, product)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Variante eliminata.")
	return redirectToVariants(r, productID)
}

func touchProduct(ctx context.Context, product models.CatalogProduct) error {
	values := db.Values{"updated_at": date.Now(ctx), "revision": product.Revision + 1}
	if product.Status == models.CatalogPublished {
		active, err := variants.WhereEq("product_id", product.ID).WhereEq("active", true).Exists(ctx)
		if err != nil {
			return err
		}
		if !active {
			values["status"] = models.CatalogDraft
		}
	}
	_, err := db.Table("catalog_products").WhereEq("id", product.ID).Update(ctx, values)
	return err
}
