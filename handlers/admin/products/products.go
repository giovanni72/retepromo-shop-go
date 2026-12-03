package products

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/media"
)

var products = db.Table("catalog_products")

type Translation struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	SEOTitle       string `json:"seo_title"`
	SEODescription string `json:"seo_description"`
}

type productForm struct {
	Translation
	Model           string                        `json:"model" transform:"uppercase"`
	Slug            string                        `json:"slug" transform:"lowercase"`
	Price           string                        `json:"price"`
	Stock           int                           `json:"stock"`
	ManageStock     bool                          `json:"manage_stock"`
	Status          string                        `json:"status"`
	CategoryID      *int64                        `json:"category_id"`
	BrandID         *int64                        `json:"brand_id"`
	TaxClassID      *int64                        `json:"tax_class_id"`
	ImageKey        validation.Sometimes[*string] `json:"image_key"`
	MinimumQuantity int                           `json:"minimum_quantity"`
	Packs           int                           `json:"packs"`
	Revision        *int64                        `json:"revision"`
	OptionIDs       *[]int64                      `json:"option_ids"`
	Gallery         *[]string                     `json:"gallery"`
	English         *Translation                  `json:"english"`
}

func Create(r *web.Request) *web.Response {
	return renderEditor(r, models.CatalogProduct{Status: models.CatalogDraft, ManageStock: true, MinimumQuantity: 1, Packs: 1})
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	product, err := products.Find[models.CatalogProduct](r, id)
	if err != nil {
		return web.Fail(err)
	}
	return renderEditor(r, product)
}

func renderEditor(r *web.Request, product models.CatalogProduct) *web.Response {
	references, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	options, err := catalog.Options(r, nil, false)
	if err != nil {
		return web.Fail(err)
	}
	optionIDs, gallery := []int64{}, []string{}
	english := Translation{}
	var count int
	if product.ID != 0 {
		optionIDs, err = catalog.OptionIDs(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		count, err = db.Table("catalog_variants").WhereEq("product_id", product.ID).Count(r)
		if err != nil {
			return web.Fail(err)
		}
		gallery, err = productGallery(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		english, err = db.Table("catalog_products_translations").WhereEq("entity_id", product.ID).
			WhereEq("locale", "en").First[Translation](r)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return web.Fail(err)
		}
	}
	return inertia.Render("Admin/Catalog/ProductForm", inertia.Props{
		"product": product, "references": references, "options": options,
		"optionIds": optionIDs, "variantCount": count, "gallery": gallery, "english": english,
	})
}

func Store(r *web.Request) *web.Response {
	return save(r, 0)
}

func Update(r *web.Request) *web.Response {
	id, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	if id <= 0 {
		return web.Abort(404)
	}
	return save(r, id)
}

func save(r *web.Request, id int64) *web.Response {
	var form productForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	productID := id
	err := db.Transaction(r, func(ctx context.Context) error {
		var existing models.CatalogProduct
		if id != 0 {
			var err error
			existing, err = catalog.ProductForUpdate(ctx, id)
			if err != nil {
				return err
			}
			if form.Revision == nil || *form.Revision != existing.Revision {
				return catalog.Invalid("revision", "Il prodotto è cambiato. Ricarica la scheda prima di riprovare.")
			}
		}
		previousOptions, err := catalog.OptionIDs(ctx, id)
		if err != nil {
			return err
		}
		optionIDs := previousOptions
		if form.OptionIDs != nil {
			optionIDs = *form.OptionIDs
		}
		if err := validateOptions(ctx, id, previousOptions, optionIDs); err != nil {
			return err
		}
		variable := len(optionIDs) != 0
		wasVariable := len(previousOptions) != 0
		values, err := form.validated(ctx, id, variable, wasVariable)
		if err != nil {
			return err
		}
		images, err := form.validateImages(ctx, existing)
		if err != nil {
			return err
		}
		for key, value := range images["image_key"].Columns() {
			values[key] = value
		}
		values["updated_at"] = date.Now(ctx)
		if id == 0 {
			values["created_at"] = values["updated_at"]
			productID, err = products.InsertGetID(ctx, values)
		} else {
			values["revision"] = existing.Revision + 1
			if stock, ok := values["stock"].(int); ok && stock != existing.Stock {
				values["stock_revision"] = existing.StockRevision + 1
			}
			_, err = products.WhereEq("id", id).Update(ctx, values)
		}
		if err != nil {
			return err
		}
		if !slices.Equal(previousOptions, optionIDs) {
			if err := saveOptions(ctx, productID, optionIDs); err != nil {
				return err
			}
		}
		return saveContent(ctx, productID, form.English, form.Gallery, images)
	})
	if err != nil {
		switch catalog.Constraint(err) {
		case "catalog_products_model_unique":
			return web.Invalid("model", "Questo codice modello è già presente.")
		case "catalog_products_slug_unique":
			return web.Invalid("slug", "Questo indirizzo è già associato a un prodotto.")
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Prodotto salvato.")
	return web.RedirectRoute("catalog.products.edit", "product", productID)
}

func (f *productForm) validated(ctx context.Context, id int64, variable, wasVariable bool) (db.Values, error) {
	var invalid validation.Errors
	checkTranslation(&invalid, "", f.Translation, true)
	if f.English != nil {
		checkTranslation(&invalid, "english.", *f.English, false)
	}
	if !catalog.ValidCode(f.Model) {
		invalid.Add("model", "Inserisci un codice modello valido, fino a 64 caratteri.")
	}
	if !catalog.ValidSlug(f.Slug) {
		invalid.Add("slug", "Usa lettere minuscole, numeri e trattini.")
	}
	if f.MinimumQuantity < 1 || f.MinimumQuantity > catalog.MaxQuantity {
		invalid.Add("minimum_quantity", "Inserisci una quantità da 1 a 999999.")
	}
	if f.Packs < 1 || f.Packs > catalog.MaxQuantity {
		invalid.Add("packs", "Inserisci un multiplo da 1 a 999999.")
	}
	if f.Status != models.CatalogDraft && f.Status != models.CatalogPublished {
		invalid.Add("status", "Scegli Bozza o Pubblicato.")
	}
	values := db.Values{
		"name": f.Name, "model": f.Model, "slug": f.Slug, "description": f.Description,
		"seo_title": f.SEOTitle, "seo_description": f.SEODescription, "manage_stock": f.ManageStock,
		"status": f.Status, "minimum_quantity": f.MinimumQuantity, "packs": f.Packs,
		"category_id": f.CategoryID, "brand_id": f.BrandID, "tax_class_id": f.TaxClassID,
	}
	if !variable && !wasVariable {
		price, valid := catalog.PriceCents(f.Price)
		if !valid {
			invalid.Add("price", "Inserisci un prezzo da 0 con al massimo due decimali.")
		}
		if f.ManageStock {
			if f.Stock < 0 || f.Stock > catalog.MaxQuantity {
				invalid.Add("stock", "Inserisci una giacenza da 0 a 999999.")
			}
			values["stock"] = f.Stock
		}
		values["price_cents"] = price
	}
	if wasVariable && !variable {
		values["status"] = models.CatalogDraft
	}
	if len(invalid) != 0 {
		return nil, &web.InputError{Fields: invalid}
	}
	published := values["status"] == models.CatalogPublished
	if err := validateReferences(ctx, f, published); err != nil {
		return nil, err
	}
	if published && variable {
		active, err := db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("active", true).Exists(ctx)
		if err != nil {
			return nil, err
		}
		if !active {
			return nil, catalog.Invalid("status", "Salva una bozza e aggiungi almeno una variante attiva prima di pubblicare.")
		}
	}
	return values, nil
}

func checkTranslation(errors *validation.Errors, prefix string, value Translation, required bool) {
	catalog.CheckText(errors, prefix+"name", value.Name, 120, required, false)
	catalog.CheckText(errors, prefix+"description", value.Description, 4000, false, true)
	catalog.CheckText(errors, prefix+"seo_title", value.SEOTitle, 120, false, false)
	catalog.CheckText(errors, prefix+"seo_description", value.SEODescription, 320, false, false)
}

func productGallery(ctx context.Context, id int64) ([]string, error) {
	return db.Table("catalog_product_images").WhereEq("product_id", id).OrderBy("position").
		SelectRaw("COALESCE('media:' || media_id, image_key)").Get[string](ctx)
}

func (f *productForm) validateImages(ctx context.Context, existing models.CatalogProduct) (map[string]media.Reference, error) {
	main := media.Reference{ImageKey: existing.ImageKey, MediaID: existing.MediaID}
	valid := true
	if f.ImageKey.Present {
		main, valid = media.ParseReference(f.ImageKey.Value, catalog.ValidImage)
	}
	if !valid {
		return nil, catalog.Invalid("image_key", "Scegli un’immagine valida dalla libreria.")
	}
	images := map[string]media.Reference{"image_key": main}
	var gallery []string
	if f.Gallery != nil {
		gallery = *f.Gallery
	} else if existing.ID != 0 && main.Value() != "" {
		var err error
		gallery, err = productGallery(ctx, existing.ID)
		if err != nil {
			return nil, err
		}
	}
	if len(gallery) > 12 {
		return nil, catalog.Invalid("gallery", "La galleria può contenere fino a 12 immagini.")
	}
	seen := map[string]bool{main.Value(): true}
	var invalid validation.Errors
	for i, value := range gallery {
		field := fmt.Sprintf("gallery.%d", i)
		ref, valid := media.ParseReference(&value, catalog.ValidImage)
		if !valid || ref.Value() == "" || seen[ref.Value()] {
			invalid.Add(field, "Scegli un’immagine valida e diversa dalle altre.")
		}
		seen[ref.Value()] = true
		images[field] = ref
	}
	if len(invalid) != 0 {
		return nil, &web.InputError{Fields: invalid}
	}
	return images, media.CheckReferences(ctx, images)
}

func validateReferences(ctx context.Context, f *productForm, published bool) error {
	if published && f.TaxClassID == nil {
		return catalog.Invalid("tax_class_id", "Scegli una classe fiscale prima di pubblicare.")
	}
	for _, ref := range []struct {
		field, table string
		id           *int64
	}{
		{"category_id", "catalog_categories", f.CategoryID},
		{"brand_id", "catalog_brands", f.BrandID},
		{"tax_class_id", "catalog_tax_classes", f.TaxClassID},
	} {
		if ref.id == nil {
			continue
		}
		active, err := db.Table(ref.table).WhereEq("id", *ref.id).SharedLock().Value[bool](ctx, "active")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && published && !active) {
			return catalog.Invalid(ref.field, "Scegli una voce esistente e attiva per la pubblicazione.")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func validateOptions(ctx context.Context, id int64, previous, current []int64) error {
	if slices.Equal(previous, current) {
		return nil
	}
	if len(current) > 3 {
		return catalog.Invalid("option_ids", "Scegli fino a tre opzioni diverse.")
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if variants {
		return catalog.Invalid("option_ids", "Rimuovi le varianti esistenti prima di cambiare le opzioni del prodotto.")
	}
	if len(current) > 0 {
		count, err := db.Table("catalog_options").WhereIn("id", current).Count(ctx)
		if err != nil {
			return err
		}
		if count != len(current) {
			return catalog.Invalid("option_ids", "Scegli fino a tre opzioni esistenti e diverse.")
		}
	}
	return nil
}

func saveOptions(ctx context.Context, id int64, optionIDs []int64) error {
	options := db.Table("catalog_product_options")
	if _, err := options.WhereEq("product_id", id).Delete(ctx); err != nil {
		return err
	}
	if len(optionIDs) == 0 {
		return nil
	}
	rows := make([]db.Values, len(optionIDs))
	for i, optionID := range optionIDs {
		rows[i] = db.Values{"product_id": id, "option_id": optionID, "position": i + 1}
	}
	return options.Insert(ctx, rows...)
}

func saveContent(ctx context.Context, id int64, english *Translation, gallery *[]string, images map[string]media.Reference) error {
	if english != nil {
		translations := db.Table("catalog_products_translations")
		if *english == (Translation{}) {
			if _, err := translations.WhereEq("entity_id", id).WhereEq("locale", "en").Delete(ctx); err != nil {
				return err
			}
		} else {
			row := db.Values{
				"entity_id": id, "locale": "en", "name": english.Name, "description": english.Description,
				"seo_title": english.SEOTitle, "seo_description": english.SEODescription,
			}
			if _, err := translations.Upsert(ctx, []db.Values{row}, []string{"entity_id", "locale"},
				[]string{"name", "description", "seo_title", "seo_description"}); err != nil {
				return err
			}
		}
	}
	if gallery == nil {
		return nil
	}
	table := db.Table("catalog_product_images")
	if _, err := table.WhereEq("product_id", id).Delete(ctx); err != nil {
		return err
	}
	if len(*gallery) == 0 {
		return nil
	}
	rows := make([]db.Values, len(*gallery))
	for i := range *gallery {
		row := images[fmt.Sprintf("gallery.%d", i)].Columns()
		row["product_id"], row["position"] = id, i+1
		rows[i] = row
	}
	return table.Insert(ctx, rows...)
}

func Destroy(r *web.Request) *web.Response {
	id, err := r.PathInt("product")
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
	if !form.Confirm {
		return web.Invalid("confirm", "Conferma l’eliminazione del prodotto.")
	}
	if form.Revision == nil {
		return web.Invalid("confirm", "Ricarica la scheda prodotto prima di confermare l’eliminazione.")
	}
	count, err := products.WhereEq("id", id).WhereEq("revision", *form.Revision).Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if count == 0 {
		return web.Invalid("confirm", "Il prodotto è già stato rimosso o modificato. Ricarica la pagina.")
	}
	inertia.Flash(r, "toast", "Prodotto eliminato.")
	return web.RedirectRoute("catalog.products")
}
