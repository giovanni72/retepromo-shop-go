package products

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/handlers/admin/livevalidation"
	p "app/internal/configprotocol"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/operationlog"
)

const duplicateModel = "This model code already exists."

const duplicateSlug = "This address is already assigned to a product."

var products = db.Table("catalog_products")

var productWeight = regexp.MustCompile(`^[0-9]{1,6}([.,][0-9]{1,4})?$`)

type ProductForm struct {
	Translations map[string]catalog.Translation `json:"translations,omitempty"`
	Promotion    *promotionInput                `json:"promotion"`
	EAN          validation.Sometimes[*string]  `json:"ean"`
	Location     validation.Sometimes[*string]  `json:"location"`
	Weight       validation.Sometimes[*string]  `json:"weight"`
	SortOrder    *int                           `json:"sort_order"`
	BestSeller   *bool                          `json:"best_seller"`
	Promo        *bool                          `json:"promo"`
	catalog.ProductFields
	Printing         *p.Assignment             `json:"printing"`
	Variants         []variantChange           `json:"variants"`
	LegacyCategoryID *int64                    `json:"category_id,omitempty"`
	Attributes       *[]catalog.AttributeValue `json:"attributes"`
	RelatedIDs       *[]int64                  `json:"related_ids"`
	RelatedMode      *string                   `json:"related_mode"`
	Currency         string                    `json:"currency"`
	PriceMode        string                    `json:"price_mode"`
	Revision         *int64                    `json:"revision"`
	OptionIDs        *[]int64                  `json:"option_ids"`
}

func (f ProductForm) applyDetails(ctx context.Context, values db.Values) error {
	if f.EAN.Present {
		value := ""
		if f.EAN.Value != nil {
			value = *f.EAN.Value
		}
		if utf8.RuneCountInString(value) > 20 {
			return catalog.Invalid("ean", lang.Get(ctx, "Enter up to 20 characters."))
		}
		values["ean"] = value
	}
	if f.Location.Present {
		value := ""
		if f.Location.Value != nil {
			value = *f.Location.Value
		}
		if utf8.RuneCountInString(value) > 100 {
			return catalog.Invalid("location", lang.Get(ctx, "Enter up to 100 characters."))
		}
		values["location"] = value
	}
	if f.Weight.Present {
		values["weight"] = nil
		if weight := f.Weight.Value; weight != nil && *weight != "" {
			if !productWeight.MatchString(*weight) {
				return catalog.Invalid("weight", lang.Get(ctx, "Enter a weight from 0 to 999999.9999 kg with up to four decimal places."))
			}
			values["weight"] = strings.Replace(*weight, ",", ".", 1)
		}
	}
	if f.SortOrder != nil {
		if *f.SortOrder < 0 || *f.SortOrder > 2147483647 {
			return catalog.Invalid("sort_order", lang.Get(ctx, "Enter an integer from 0 to 2147483647."))
		}
		values["sort_order"] = *f.SortOrder
	}
	if f.BestSeller != nil {
		values["best_seller"] = *f.BestSeller
	}
	if f.Promo != nil {
		values["promo"] = *f.Promo
	}
	return nil
}

type variantCommerce struct {
	MinimumPrice *int64 `json:"minimum_price"`
	MaximumPrice *int64 `json:"maximum_price"`
	Stock        int64  `json:"stock"`
}

func Create(r *web.Request) *web.Response {
	settings, err := fiscal.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	return renderEditor(r, newProduct(settings), nil)
}

func Edit(r *web.Request) *web.Response {
	id, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	product, err := products.Find[models.CatalogProduct](db.Writer(r), id)
	if err != nil {
		return web.Fail(err)
	}
	return renderEditor(r, product, nil)
}

func renderEditor(r *web.Request, product models.CatalogProduct, draft *editorDraft) *web.Response {
	ctx := db.Writer(r)
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}
	references, err := catalog.Choices(r)
	if err != nil {
		return web.Fail(err)
	}
	optionIDs, gallery := []int64{}, []string{}
	english := catalog.Translation{}
	translations := map[string]catalog.Translation{}
	variants := []models.CatalogVariant{}
	var commerce *variantCommerce
	var publicURL string
	attributes := []catalog.AttributeValue{}
	categoryIDs := []int64{}
	related := []catalog.ProductChoice{}
	definitions, err := catalog.Attributes.OrderBy("sort_order").OrderBy("name").OrderBy("id").Get[catalog.Attribute](r)
	if err != nil {
		return web.Fail(err)
	}
	groups, err := catalog.AttributeGroups.OrderBy("sort_order").OrderBy("name").OrderBy("id").Get[catalog.AttributeGroup](r)
	if err != nil {
		return web.Fail(err)
	}
	if product.ID != 0 {
		categoryIDs, err = catalog.CategoryIDs(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		attributes, err = catalog.SpecificationValues(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		related, err = catalog.RelatedChoices(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		optionIDs, err = catalog.OptionIDs(ctx, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		if len(optionIDs) != 0 {
			variants, err = db.Table("catalog_variants").WhereEq("product_id", product.ID).
				OrderBy("sku").OrderBy("id").Get[models.CatalogVariant](ctx)
			if err != nil {
				return web.Fail(err)
			}
			commerce = &variantCommerce{}
			for i := range variants {
				v := &variants[i]
				if !v.Active {
					continue
				}
				if commerce.MinimumPrice == nil || v.PriceCents < *commerce.MinimumPrice {
					commerce.MinimumPrice = &v.PriceCents
				}
				if commerce.MaximumPrice == nil || v.PriceCents > *commerce.MaximumPrice {
					commerce.MaximumPrice = &v.PriceCents
				}
				commerce.Stock += int64(v.Stock)
			}
		}
		if product.Status == models.CatalogPublished {
			visible, err := catalog.PublicProducts.WhereEq("id", product.ID).WhereEq("slug", product.Slug).Exists(ctx)
			if err != nil {
				return web.Fail(err)
			}
			if visible {
				publicURL = "/products/" + product.Slug
			}
		}
		gallery, err = catalog.ProductGallery(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		translations, err = catalog.ExtraTranslations(r, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		english, err = db.Table("catalog_products_translations").WhereEq("entity_id", product.ID).
			WhereEq("locale", "en").First[catalog.Translation](r)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return web.Fail(err)
		}
	}
	// Existing variants lock the product axes. Only those options can be edited.
	var choices []int64
	if len(variants) > 0 {
		choices = optionIDs
	}
	options, err := catalog.Options(ctx, choices, true)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{
		"priceMode": settings.PriceMode, "currency": settings.Currency, "product": product, "references": references, "options": options,
		"categoryIds": categoryIDs, "attributes": attributes, "attributeDefinitions": definitions, "attributeGroups": groups, "related": related, "optionIds": optionIDs, "variantCount": len(variants), "variants": variants, "gallery": gallery, "english": english, "translations": translations,
		"variantCommerce": commerce, "publicUrl": publicURL, "csrfToken": r.Session().Token(),
		"section": editorSection(r.URL.Query().Get("section")),
	}
	if services.From(r).ConfiguratorReady(r) {
		editor, err := customization.LoadPrintEditor(ctx, product.ID)
		if err != nil {
			return web.Fail(err)
		}
		props["printCatalog"] = editor
	}
	if draft != nil {
		for key, value := range draft.props {
			props[key] = value
		}
	}
	response := inertia.Render("Admin/Catalog/ProductForm", props)
	if draft != nil && draft.invalid {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	return response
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
	if r.IsPrecognitive() {
		var fields struct {
			Model string `json:"model" transform:"uppercase"`
			Slug  string `json:"slug" transform:"lowercase"`
		}
		return web.Fail(r.ValidateInto(&fields,
			livevalidation.Text(&fields.Model, catalog.InvalidModelMessage, catalog.ValidCode,
				model.Unique[models.CatalogProduct]("model").Ignore(id).Message(duplicateModel)),
			livevalidation.Text(&fields.Slug, catalog.InvalidSlugMessage, catalog.ValidSlug,
				model.Unique[models.CatalogProduct]("slug").Ignore(id).Message(duplicateSlug))))
	}
	var input editorInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if input.Native {
		input.normalize()
		if input.Action != "" {
			return previewEditor(r, id, input, nil)
		}
	}
	form := input.ProductForm
	if form.Printing != nil {
		svc := services.From(r)
		views := svc.ConfiguratorViews()
		if views == nil || svc.ConfiguratorState(r) != customization.Ready || r.Header.Get("X-Configurator-Version") != views.Digest {
			return web.Invalid("printing", lang.Get(r, "Configurator not available or updated. Reload the page before saving."))
		}
		decision, err := svc.Configurator.Active().Evaluate(r, p.Request{Operation: "assignment", Assignment: form.Printing})
		if err != nil {
			return web.Invalid("printing", lang.Get(r, "Configurator not available. Try again soon."))
		}
		if issue := decision.Issue; issue != nil {
			return web.Invalid("printing", issue.Message)
		}
	}
	productID := id
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		required := adminaccess.ProductsWrite
		if id == 0 {
			required = adminaccess.ProductsCreate
		}
		role, err := adminaccess.CheckActor(ctx, required)
		if err != nil {
			return err
		}
		if form.Promotion != nil && !role.Has(adminaccess.ProductsPromotions) {
			return auth.Allow(false)
		}
		for _, row := range form.Variants {
			if (row.ID == 0 && !role.Has(adminaccess.VariantsCreate)) ||
				(row.Remove && !role.Has(adminaccess.VariantsDelete)) ||
				(row.SpecialPrice.Present && !role.Has(adminaccess.ProductsPromotions)) {
				return auth.Allow(false)
			}
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if err := settings.CheckCurrency(r, form.Currency); err != nil {
			return err
		}
		if form.PriceMode != "" && form.PriceMode != settings.PriceMode {
			return catalog.Invalid("price_mode", lang.Get(r, "The VAT mode has changed. Reload the card and recheck the amount."))
		}
		var existing models.CatalogProduct
		if id != 0 {
			var err error
			existing, err = catalog.ProductForUpdate(ctx, id)
			if err != nil {
				return err
			}
			if form.Revision == nil || *form.Revision != existing.Revision {
				return catalog.Invalid("revision", lang.Get(r, "The product has changed. Reload the card before retrying."))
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
		if err := catalog.ValidateProductOptions(ctx, id, previousOptions, optionIDs); err != nil {
			return err
		}
		variable := len(optionIDs) != 0
		wasVariable := len(previousOptions) != 0
		if form.CategoryIDs == nil && id != 0 {
			form.CategoryIDs, err = catalog.CategoryIDs(ctx, id)
			if err != nil {
				return err
			}
		}
		form.CategoryIDs = catalog.CategorySet(form.CategoryIDs, form.LegacyCategoryID)
		values, err := form.ValidateFields(ctx, variable, wasVariable)
		if err != nil {
			return err
		}
		if err := form.Promotion.apply(ctx, values, variable); err != nil {
			return err
		}
		if err := form.applyDetails(ctx, values); err != nil {
			return err
		}
		if form.DescriptionRich == nil && existing.Description == form.Description {
			values["description_rich"] = existing.DescriptionRich
		}
		images, err := form.ValidateImages(ctx, existing, role.Has(adminaccess.MediaRead))
		if err != nil {
			return err
		}
		for key, value := range images["image_key"].Columns() {
			values[key] = value
		}
		if form.RelatedMode != nil {
			if !slices.Contains([]string{"none", "category", "brand", "either"}, *form.RelatedMode) {
				return catalog.Invalid("related_mode", lang.Get(r, "Choose a valid suggestion mode."))
			}
			values["related_mode"] = *form.RelatedMode
		}
		values["updated_at"] = date.Now(ctx)
		if id == 0 {
			values["created_at"] = values["updated_at"]
			productID, err = products.InsertGetID(ctx, values)
		} else {
			values["revision"] = existing.Revision + 1
			stock, writesStock := values["stock"].(int)
			if (writesStock && stock != existing.Stock) || form.ManageStock != existing.ManageStock {
				values["stock_revision"] = existing.StockRevision + 1
			}
			_, err = products.WhereEq("id", id).Update(ctx, values)
		}
		if err != nil {
			return err
		}
		if !slices.Equal(previousOptions, optionIDs) {
			if err := catalog.SaveProductOptions(ctx, productID, optionIDs); err != nil {
				return err
			}
		}
		if f := form.Printing; f != nil {
			if !variable && *f.CodeID != 0 {
				return catalog.Invalid("printing", lang.Get(r, "Select the product options before assigning a print code."))
			}
			if err := customization.SaveAssignment(ctx, productID, *f); err != nil {
				if errors.Is(err, customization.ErrInvalidAssignment) || db.IsUniqueViolation(err) || db.FailureOf(err) == db.ForeignKeyViolation {
					return catalog.Invalid("printing", lang.Get(r, "Check the print code and combinations excluded for the product."))
				}
				return err
			}
		}
		if len(form.Variants) > 0 {
			if !variable || form.Currency == "" || form.PriceMode == "" {
				return catalog.Invalid("variants", lang.Get(r, "Check the options and price settings."))
			}
			if err := saveVariants(ctx, productID, optionIDs, form.Variants, form.ManageStock, role.Has(adminaccess.MediaRead)); err != nil {
				return err
			}
		}
		if variable && values["status"] == models.CatalogPublished {
			if err := catalog.ValidatePublicationVariants(ctx, productID); err != nil {
				return err
			}
		}
		if err := catalog.ReplaceCategoryIDs(ctx, productID, form.CategoryIDs); err != nil {
			return err
		}
		if err := catalog.SaveProductDetails(ctx, productID, form.Attributes, form.RelatedIDs); err != nil {
			return err
		}
		for code, value := range form.Translations {
			if code == "en" {
				return catalog.Invalid("locale", lang.Get(r, "Use the English field."))
			}
			if err := catalog.SaveTranslation(ctx, productID, code, &value); err != nil {
				return err
			}
		}
		return catalog.SaveProductContent(ctx, productID, form.English, form.Gallery, images)
	})
	if err != nil {
		switch catalog.Constraint(err) {
		case "shop_limit_products":
			err = catalog.Invalid("model", lang.Get(r, catalog.ProductLimitMessage))
		case "catalog_products_model_unique":
			err = catalog.Invalid("model", lang.Get(r, duplicateModel))
		case "catalog_products_slug_unique":
			err = catalog.Invalid("slug", lang.Get(r, duplicateSlug))
		}
		var invalid *web.InputError
		if input.Native && errors.As(err, &invalid) {
			return previewEditor(r, id, input, invalid.Fields)
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Saved product."))
	if input.Native {
		return web.RedirectRoute("catalog.products.edit", "product", productID, "section", editorSection(input.Section))
	}
	return web.RedirectRoute("catalog.products.edit", "product", productID)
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
		return web.Invalid("confirm", lang.Get(r, "Confirm deletion of the product."))
	}
	if form.Revision == nil {
		return web.Invalid("confirm", lang.Get(r, "Reload the product sheet before confirming the removal."))
	}
	count, err := operationlog.TransactionValue(r, func(ctx context.Context) (int64, error) {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsDelete); err != nil {
			return 0, err
		}
		return products.WhereEq("id", id).WhereEq("revision", *form.Revision).Delete(ctx)
	})
	if err != nil {
		return web.Fail(err)
	}
	if count == 0 {
		return web.Invalid("confirm", lang.Get(r, "The product has already been removed or modified. Reload the page."))
	}
	inertia.Flash(r, "toast", lang.Get(r, "Deleted product."))
	return web.RedirectRoute("catalog.products")
}
