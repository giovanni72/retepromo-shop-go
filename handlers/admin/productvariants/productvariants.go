package productvariants

import (
	"context"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/media"
)

var variants = db.Table("catalog_variants")

type variantForm struct {
	SKU      string                        `json:"sku" transform:"uppercase"`
	Price    string                        `json:"price"`
	Stock    int                           `json:"stock"`
	Active   bool                          `json:"active"`
	ImageKey validation.Sometimes[*string] `json:"image_key"`
	ValueIDs []int64                       `json:"value_ids"`
	Revision *int64                        `json:"revision"`
}

type variantFilters struct {
	Search string `json:"q"`
	Status string `json:"status"`
}

func Index(r *web.Request) *web.Response {
	productID, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	product, err := db.Table("catalog_products").Find[models.CatalogProduct](r, productID)
	if err != nil {
		return web.Fail(err)
	}
	ids, err := catalog.OptionIDs(r, productID)
	if err != nil {
		return web.Fail(err)
	}
	options, err := catalog.Options(r, ids, true)
	if err != nil {
		return web.Fail(err)
	}
	byID := make(map[int64]catalog.Option, len(options))
	for _, option := range options {
		byID[option.ID] = option
	}
	axes := make([]catalog.Option, len(ids))
	for i, id := range ids {
		axes[i] = byID[id]
	}
	filters, err := r.Query[variantFilters]()
	if err != nil {
		return web.Fail(err)
	}
	query := variants.WhereEq("product_id", productID)
	if q := strings.ToLower(strings.TrimSpace(filters.Search)); q != "" {
		query = query.WhereGroup(func(qb *db.Query) *db.Query {
			return qb.WhereRaw("strpos(lower(sku), ?) > 0", q).
				OrWhereRaw(`EXISTS (SELECT 1 FROM catalog_variant_values c JOIN catalog_option_values v ON v.id = c.value_id
					WHERE c.variant_id = catalog_variants.id AND strpos(lower(v.name), ?) > 0)`, q)
		})
	}
	switch filters.Status {
	case "active":
		query = query.WhereEq("active", true)
	case "inactive":
		query = query.WhereEq("active", false)
	}
	page, err := query.OrderBy("sku").OrderBy("id").Paginate[models.CatalogVariant](r, r.Page(25))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/Variants", inertia.Props{
		"product": product, "axes": axes, "variants": page.WithQueryString(), "filters": filters,
	})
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
	err = db.Transaction(r, func(ctx context.Context) error {
		product, err := catalog.ProductForUpdate(ctx, productID)
		if err != nil {
			return err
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
		image := media.Reference{ImageKey: existing.ImageKey, MediaID: existing.MediaID}
		if form.ImageKey.Present {
			var valid bool
			image, valid = media.ParseReference(form.ImageKey.Value, catalog.ValidImage)
			if !valid {
				return catalog.Invalid("image_key", "Scegli un’immagine valida dalla libreria.")
			}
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
		pivot := db.Table("catalog_variant_values")
		if _, err := pivot.WhereEq("variant_id", variantID).Delete(ctx); err != nil {
			return err
		}
		rows := make([]db.Values, len(form.ValueIDs))
		for i, valueID := range form.ValueIDs {
			rows[i] = db.Values{"variant_id": variantID, "value_id": valueID}
		}
		if err := pivot.Insert(ctx, rows...); err != nil {
			return err
		}
		return touchProduct(ctx, product)
	})
	if err != nil {
		switch catalog.Constraint(err) {
		case "catalog_variants_sku_unique":
			return web.Invalid("sku", "Questo SKU è già assegnato a una variante.")
		case "catalog_variants_unique_values":
			return web.Invalid("value_ids", "Questa combinazione di opzioni esiste già.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Variante salvata.")
	return web.RedirectRoute("catalog.variants", "product", productID)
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
	values, err := db.Table("catalog_option_values").WhereIn("id", f.ValueIDs).SharedLock().Get[catalog.OptionValue](ctx)
	if err != nil {
		return 0, err
	}
	owners := make(map[int64]int64, len(values))
	for _, value := range values {
		owners[value.ID] = value.OptionID
	}
	for i, id := range f.ValueIDs {
		if owners[id] != optionIDs[i] {
			return 0, catalog.Invalid("value_ids", "La combinazione contiene un valore estraneo a una delle opzioni.")
		}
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
	err = db.Transaction(r, func(ctx context.Context) error {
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
	return web.RedirectRoute("catalog.variants", "product", productID)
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
