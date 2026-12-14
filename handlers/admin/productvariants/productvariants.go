package productvariants

import (
	"context"
	"errors"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/media"
	"app/support/operationlog"
)

var variants = db.Table("catalog_variants")

type variantForm struct {
	SKU                  string                        `json:"sku" transform:"uppercase"`
	Price                string                        `json:"price"`
	Stock                int                           `json:"stock"`
	Active               bool                          `json:"active"`
	ImageKey             validation.Sometimes[*string] `json:"image_key"`
	ValueIDs             []int64                       `json:"value_ids"`
	Revision             *int64                        `json:"revision"`
	ProductStockRevision *int64                        `json:"product_stock_revision"`
	Currency             string                        `json:"currency"`
	PriceMode            string                        `json:"price_mode"`
	Native               bool                          `json:"native"`
	Action               string                        `json:"editor_action"`
	ImageSearch          string                        `json:"image_search"`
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
		owned := variants.WhereEq("product_id", productID)
		var existing models.CatalogVariant
		if variantID != 0 {
			existing, err = owned.Find[models.CatalogVariant](ctx, variantID)
			if err != nil {
				return err
			}
			if form.Revision == nil || *form.Revision != existing.Revision {
				return catalog.Invalid("revision", "La variante è cambiata. Ricarica la pagina prima di riprovare.")
			}
		}
		stock := existing.Stock
		if product.ManageStock {
			stock = form.Stock
		}
		price, err := form.validated(ctx, productID, stock)
		if err != nil {
			return err
		}
		linked, err := catalog.LinkedOffer(ctx, productID)
		if err != nil {
			return err
		}
		if linked && (variantID == 0 || price != existing.PriceCents || form.Active != existing.Active) {
			return catalog.Invalid("price", "Gestisci selezione e prezzi delle varianti dal catalogo fornitori.")
		}
		image := media.Reference{ImageKey: existing.ImageKey, MediaID: existing.MediaID}
		if form.ImageKey.Present {
			var valid bool
			image, valid = media.ParseReference(form.ImageKey.Value, catalog.ValidImage)
			if !valid {
				return catalog.Invalid("image_key", "Scegli un’immagine valida dalla libreria.")
			}
		}
		if image.MediaID != nil && (existing.MediaID == nil || *image.MediaID != *existing.MediaID) && !role.Has(adminaccess.MediaRead) {
			return auth.Allow(false)
		}
		if err := media.CheckReferences(ctx, map[string]media.Reference{"image_key": image}); err != nil {
			return err
		}
		values := db.Values{
			"sku": form.SKU, "price_cents": price, "stock": stock, "active": form.Active,
			"image_key": image.ImageKey, "media_id": image.MediaID, "value_ids": db.NewJSON(form.ValueIDs), "updated_at": date.Now(ctx),
		}
		if variantID == 0 {
			values["product_id"] = productID
			values["created_at"] = values["updated_at"]
			variantID, err = variants.InsertGetID(ctx, values)
		} else {
			values["revision"] = existing.Revision + 1
			if stock != existing.Stock {
				values["stock_revision"] = existing.StockRevision + 1
			}
			_, err = owned.WhereEq("id", variantID).Update(ctx, values)
		}
		if err != nil {
			return err
		}
		if err := catalog.SaveVariantValues(ctx, variantID, form.ValueIDs); err != nil {
			return err
		}
		return touchProduct(ctx, product)
	})
	if err != nil {
		switch catalog.Constraint(err) {
		case "catalog_variants_sku_unique":
			err = catalog.Invalid("sku", "Questo SKU è già assegnato a una variante.")
		case "catalog_variants_unique_values":
			err = catalog.Invalid("value_ids", "Questa combinazione di opzioni esiste già.")
		}
		var invalid *web.InputError
		if form.Native && errors.As(err, &invalid) {
			return renderEditor(r, productID, variantID, &form, invalid.Fields)
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Variante salvata.")
	return redirectToVariants(r, productID)
}

func (f *variantForm) validated(ctx context.Context, productID int64, stock int) (int64, error) {
	var invalid validation.Errors
	if !catalog.ValidCode(f.SKU) {
		invalid.Add("sku", "Inserisci uno SKU valido, fino a 64 caratteri.")
	}
	price, valid := catalog.PriceCents(f.Price)
	if !valid {
		invalid.Add("price", "Inserisci un prezzo da 0 con al massimo due decimali.")
	}
	if stock < 0 || stock > catalog.MaxQuantity {
		invalid.Add("stock", "Inserisci una giacenza da 0 a 999999.")
	}
	optionIDs, err := catalog.OptionIDs(ctx, productID)
	if err != nil {
		return 0, err
	}
	if len(optionIDs) == 0 || len(optionIDs) != len(f.ValueIDs) {
		invalid.Add("value_ids", "Scegli un valore per ogni opzione del prodotto.")
	}
	if len(invalid) != 0 {
		return 0, &web.InputError{Fields: invalid}
	}
	if err := catalog.CheckVariantValues(ctx, optionIDs, f.ValueIDs); err != nil {
		return 0, err
	}
	return price, nil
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
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return err
		}
		product, err := catalog.ProductForUpdate(ctx, productID)
		if err != nil {
			return err
		}
		linked, err := catalog.LinkedOffer(ctx, productID)
		if err != nil {
			return err
		}
		if linked {
			return catalog.Invalid("confirm", "Escludi questa variante dal catalogo fornitori.")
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
		if err := catalog.CheckOfferPublication(ctx, product.ID, true, 0); err != nil {
			return err
		}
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
