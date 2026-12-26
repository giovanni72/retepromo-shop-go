package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/media"
	"app/support/shoplocale"
	"app/support/storecontent"
)

type Translation struct {
	DescriptionRich *bool  `json:"description_rich"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	SEOTitle        string `json:"seo_title"`
	SEODescription  string `json:"seo_description"`
}

type ProductFields struct {
	Translation
	Model           string                        `json:"model" transform:"uppercase"`
	Slug            string                        `json:"slug" transform:"lowercase"`
	Price           string                        `json:"price"`
	Stock           int                           `json:"stock"`
	ManageStock     bool                          `json:"manage_stock"`
	Status          string                        `json:"status"`
	CategoryIDs     []int64                       `json:"category_ids"`
	BrandID         *int64                        `json:"brand_id"`
	TaxClassID      *int64                        `json:"tax_class_id"`
	ImageKey        validation.Sometimes[*string] `json:"image_key"`
	MinimumQuantity int                           `json:"minimum_quantity"`
	Packs           int                           `json:"packs"`
	Gallery         *[]string                     `json:"gallery"`
	English         *Translation                  `json:"english"`
}

const InvalidModelMessage = "Enter a valid model code of up to 64 characters."
const InvalidSlugMessage = "Use tiny letters, numbers and hyphens."

func (f *ProductFields) Validate(ctx context.Context, id int64, variable, wasVariable bool) (db.Values, error) {
	values, err := f.ValidateFields(ctx, variable, wasVariable)
	if err != nil {
		return nil, err
	}
	if values["status"] == models.CatalogPublished && variable {
		if err := ValidatePublicationVariants(ctx, id); err != nil {
			return nil, err
		}
	}
	return values, nil
}

// ValidateFields checks product data before the editor applies pending variant changes.
func (f *ProductFields) ValidateFields(ctx context.Context, variable, wasVariable bool) (db.Values, error) {
	var invalid validation.Errors
	checkTranslation(ctx, &invalid, "", f.Translation, true)
	if f.English != nil {
		checkTranslation(ctx, &invalid, "english.", *f.English, false)
	}
	if !ValidCode(f.Model) {
		invalid.Add("model", lang.Get(ctx, InvalidModelMessage))
	}
	if !ValidSlug(f.Slug) {
		invalid.Add("slug", lang.Get(ctx, InvalidSlugMessage))
	}
	if f.MinimumQuantity < 1 || f.MinimumQuantity > MaxQuantity {
		invalid.Add("minimum_quantity", lang.Get(ctx, "Enter a quantity from 1 to 999999."))
	}
	if f.Packs < 1 || f.Packs > MaxQuantity {
		invalid.Add("packs", lang.Get(ctx, "Enter a multiple from 1 to 999999."))
	}
	if f.Status != models.CatalogDraft && f.Status != models.CatalogPublished {
		invalid.Add("status", lang.Get(ctx, "Choose Draft or Published."))
	}
	description, rich, err := productDescription(f.Translation)
	if err != nil {
		return nil, err
	}
	values := db.Values{
		"name": f.Name, "model": f.Model, "slug": f.Slug, "description": description, "description_rich": rich,
		"seo_title": f.SEOTitle, "seo_description": f.SEODescription, "manage_stock": f.ManageStock,
		"status": f.Status, "minimum_quantity": f.MinimumQuantity, "packs": f.Packs,
		"brand_id": f.BrandID, "tax_class_id": f.TaxClassID,
	}
	if !variable && !wasVariable {
		price, valid := PriceCents(f.Price)
		if !valid {
			invalid.Add("price", lang.Get(ctx, "Enter a price of 0 or more with up to two decimals."))
		}
		if f.ManageStock {
			if f.Stock < 0 || f.Stock > MaxQuantity {
				invalid.Add("stock", lang.Get(ctx, "Enter a stock quantity from 0 to 999999."))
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
	if err := ValidateProductReferences(ctx, f, published); err != nil {
		return nil, err
	}
	return values, nil
}

func ValidatePublicationVariants(ctx context.Context, id int64) error {
	active, err := db.Table("catalog_variants").WhereEq("product_id", id).WhereEq("active", true).Exists(ctx)
	if err != nil {
		return err
	}
	if !active {
		return Invalid("status", lang.Get(ctx, "Save a draft and add at least one active variant before publishing."))
	}
	return nil
}

func productDescription(copy Translation) (string, bool, error) {
	rich := copy.DescriptionRich != nil && *copy.DescriptionRich
	if !rich {
		return copy.Description, false, nil
	}
	body, err := storecontent.SanitizeHTML(copy.Description)
	return body, true, err
}

func checkTranslation(ctx context.Context, errors *validation.Errors, prefix string, value Translation, required bool) {
	CheckText(ctx, errors, prefix+"name", value.Name, 120, required, false)
	CheckText(ctx, errors, prefix+"description", value.Description, 16000, false, true)
	CheckText(ctx, errors, prefix+"seo_title", value.SEOTitle, 120, false, false)
	CheckText(ctx, errors, prefix+"seo_description", value.SEODescription, 320, false, false)
}

func ProductGallery(ctx context.Context, id int64) ([]string, error) {
	return db.Table("catalog_product_images").WhereEq("product_id", id).OrderBy("position").
		SelectRaw("COALESCE('media:' || media_id, image_key)").Get[string](ctx)
}

func (f *ProductFields) ValidateImages(ctx context.Context, existing models.CatalogProduct, canReadMedia bool) (map[string]media.Reference, error) {
	previousMain := media.Reference{ImageKey: existing.ImageKey, MediaID: existing.MediaID}
	main := previousMain
	valid := true
	if f.ImageKey.Present {
		main, valid = media.ParseReference(f.ImageKey.Value, ValidImage)
	}
	if !valid {
		return nil, Invalid("image_key", lang.Get(ctx, "Choose a valid image from the library."))
	}
	images := map[string]media.Reference{"image_key": main}
	var previousGallery []string
	if existing.ID != 0 && (!canReadMedia || (f.Gallery == nil && main.Value() != "")) {
		var err error
		previousGallery, err = ProductGallery(ctx, existing.ID)
		if err != nil {
			return nil, err
		}
	}
	var gallery []string
	if f.Gallery != nil {
		gallery = *f.Gallery
	} else if main.Value() != "" {
		gallery = previousGallery
	}
	if len(gallery) > 12 {
		return nil, Invalid("gallery", lang.Get(ctx, "The gallery can contain up to 12 images."))
	}
	seen := map[string]bool{main.Value(): true}
	var invalid validation.Errors
	for i, value := range gallery {
		field := fmt.Sprintf("gallery.%d", i)
		ref, valid := media.ParseReference(&value, ValidImage)
		if !valid || ref.Value() == "" || seen[ref.Value()] {
			invalid.Add(field, lang.Get(ctx, "Choose a valid image that is not already used."))
		}
		seen[ref.Value()] = true
		images[field] = ref
	}
	if len(invalid) != 0 {
		return nil, &web.InputError{Fields: invalid}
	}
	if !canReadMedia {
		for _, ref := range images {
			if ref.MediaID != nil && ref.Value() != previousMain.Value() && !slices.Contains(previousGallery, ref.Value()) {
				return nil, auth.Allow(false)
			}
		}
	}
	return images, media.CheckReferences(ctx, images)
}

func ValidateBatchProduct(ctx context.Context, row models.CatalogProduct, status string, ids []int64) error {
	validationForm := ProductFields{CategoryIDs: ids, BrandID: row.BrandID, TaxClassID: row.TaxClassID}
	if err := ValidateProductReferences(ctx, &validationForm, status == models.CatalogPublished); err != nil {
		var invalid *web.InputError
		if errors.As(err, &invalid) && len(invalid.Fields) > 0 && len(invalid.Fields[0].Messages) > 0 {
			return Invalid("action", row.Model+" · "+invalid.Fields[0].Messages[0])
		}
		return err
	}
	if status == models.CatalogPublished {
		configured, err := db.Table("catalog_product_options").WhereEq("product_id", row.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if configured {
			if err := ValidatePublicationVariants(ctx, row.ID); err != nil {
				var invalid *web.InputError
				if errors.As(err, &invalid) {
					return Invalid("action", row.Model+" · "+lang.Get(ctx, "At least one active variant is required."))
				}
				return err
			}
		}
	}
	return nil
}

func ValidateProductReferences(ctx context.Context, f *ProductFields, published bool) error {
	if err := ValidateCategories(ctx, f.CategoryIDs, published); err != nil {
		return err
	}
	if published && f.TaxClassID == nil {
		return Invalid("tax_class_id", lang.Get(ctx, "Choose a tax class before publishing."))
	}
	for _, ref := range []struct {
		field, table string
		id           *int64
	}{

		{"brand_id", "catalog_brands", f.BrandID},
		{"tax_class_id", "catalog_tax_classes", f.TaxClassID},
	} {
		if ref.id == nil {
			continue
		}
		active, err := db.Table(ref.table).WhereEq("id", *ref.id).SharedLock().Value[bool](ctx, "active")
		if errors.Is(err, sql.ErrNoRows) || (err == nil && published && !active) {
			return Invalid(ref.field, lang.Get(ctx, "Choose an existing, active entry for publication."))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func ValidateProductOptions(ctx context.Context, id int64, previous, current []int64) error {
	if slices.Equal(previous, current) {
		return nil
	}
	if len(current) > 3 {
		return Invalid("option_ids", lang.Get(ctx, "Choose up to three different options."))
	}
	variants, err := db.Table("catalog_variants").WhereEq("product_id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if variants {
		return Invalid("option_ids", lang.Get(ctx, "Remove the existing variants before changing the product options."))
	}
	if len(current) > 0 {
		count, err := db.Table("catalog_options").WhereIn("id", current).Count(ctx)
		if err != nil {
			return err
		}
		if count != len(current) {
			return Invalid("option_ids", lang.Get(ctx, "Choose up to three existing, different options."))
		}
	}
	return nil
}

func SaveProductOptions(ctx context.Context, id int64, optionIDs []int64) error {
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

func SaveProductContent(ctx context.Context, id int64, english *Translation, gallery *[]string, images map[string]media.Reference) error {
	if err := SaveTranslation(ctx, id, "en", english); err != nil {
		return err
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

func SaveTranslation(ctx context.Context, id int64, code string, translation *Translation) error {
	languages, loadErr := shoplocale.Load(ctx)
	if loadErr != nil {
		return loadErr
	}
	if !languages.Available(code) || code == "it" {
		return Invalid("locale", lang.Get(ctx, "Language unavailable."))
	}
	if translation != nil {
		var invalid validation.Errors
		prefix := "translations." + code + "."
		if code == "en" {
			prefix = "english."
		}
		checkTranslation(ctx, &invalid, prefix, *translation, false)
		if len(invalid) > 0 {
			return &web.InputError{Fields: invalid}
		}
	}
	if translation != nil {
		translations := db.Table("catalog_products_translations")
		if translation.Name == "" && translation.Description == "" && translation.SEOTitle == "" && translation.SEODescription == "" {
			if _, err := translations.WhereEq("entity_id", id).WhereEq("locale", code).Delete(ctx); err != nil {
				return err
			}
		} else {
			body, rich, err := productDescription(*translation)
			if err != nil {
				return err
			}
			row := db.Values{
				"entity_id": id, "locale": code, "name": translation.Name, "description": body, "description_rich": rich,
				"seo_title": translation.SEOTitle, "seo_description": translation.SEODescription,
			}
			if _, err := translations.Upsert(ctx, []db.Values{row}, []string{"entity_id", "locale"},
				[]string{"name", "description", "description_rich", "seo_title", "seo_description"}); err != nil {
				return err
			}
		}
	}
	return nil
}

func ExtraTranslations(ctx context.Context, id int64) (map[string]Translation, error) {
	type row struct {
		Locale string
		Translation
	}
	rows, err := db.Table("catalog_products_translations").WhereEq("entity_id", id).WhereRaw("locale NOT IN ('it','en')").Get[row](ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]Translation{}
	for _, r := range rows {
		if shoplocale.Known(r.Locale) {
			out[r.Locale] = r.Translation
		}
	}
	return out, nil
}
