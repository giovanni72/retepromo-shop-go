package catalogimport

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/media"
)

const PayloadLimit = 512 << 10

var products = db.Table("catalog_products")
var variants = db.Table("catalog_variants")

type Product struct {
	Related  RelatedTexts `json:"related_texts,omitempty"`
	SourceID string       `json:"source_id,omitempty"`
	catalog.Translation
	Model            string                         `json:"model"`
	Slug             string                         `json:"slug"`
	Price            string                         `json:"price"`
	Stock            int                            `json:"stock"`
	MinimumQuantity  int                            `json:"minimum_quantity"`
	Packs            int                            `json:"packs"`
	CategoryIDs      []int64                        `json:"category_ids,omitempty"`
	LegacyCategoryID *int64                         `json:"category_id,omitempty"`
	BrandID          *int64                         `json:"brand_id"`
	TaxClassID       *int64                         `json:"tax_class_id"`
	ImageKey         *string                        `json:"image_key"`
	Gallery          *[]string                      `json:"gallery"`
	Translations     map[string]catalog.Translation `json:"translations,omitempty"`
	English          *catalog.Translation           `json:"english"`
	OptionIDs        []int64                        `json:"option_ids"`
	NamedAxes        []string                       `json:"named_axes,omitempty"`
	Variants         []Variant                      `json:"variants"`
}

type Variant struct {
	SKU        string   `json:"sku"`
	Price      string   `json:"price"`
	Stock      int      `json:"stock"`
	Active     bool     `json:"active"`
	ValueIDs   []int64  `json:"value_ids"`
	ValueNames []string `json:"value_names,omitempty"`
	ImageKey   *string  `json:"image_key"`
}

type productPlan struct {
	Values   db.Values
	Images   map[string]media.Reference
	Product  Product
	Variants []db.Values
}

type ReviewRow struct {
	SourceID  string `json:"source_id,omitempty"`
	Name      string `json:"name"`
	Model     string `json:"model"`
	Variants  int    `json:"variants"`
	State     string `json:"state"`
	Problem   string `json:"problem,omitempty"`
	ProductID *int64 `json:"product_id,omitempty"`
	product   Product
	plan      productPlan
}

func Review(ctx context.Context, payload, source string, canReadMedia bool) ([]ReviewRow, error) {
	var input []Product
	if len(payload) > PayloadLimit || jsonv2.Unmarshal([]byte(payload), &input, jsonv2.RejectUnknownMembers(true)) != nil || len(input) < 1 || len(input) > 100 {
		return nil, catalog.Invalid("payload", lang.Get(ctx, "Enter a valid JSON array of 1 to 100 products, up to 512 KiB. Check the field names and types."))
	}
	sourceIDs := map[string]bool{}
	modelsSeen, slugs, skus := map[string]bool{}, map[string]bool{}, map[string]bool{}
	result := make([]ReviewRow, 0, len(input))
	for i, item := range input {
		if len(item.NamedAxes) > 0 {
			return nil, catalog.Invalid("payload", lang.Get(ctx, "Use option and value IDs in the JSON file."))
		}
		item.SourceID = strings.TrimSpace(item.SourceID)
		item.Name = strings.TrimSpace(item.Name)
		item.Model = strings.ToUpper(strings.TrimSpace(item.Model))
		item.Slug = strings.ToLower(strings.TrimSpace(item.Slug))
		row := ReviewRow{SourceID: item.SourceID, Name: item.Name, Model: item.Model, Variants: len(item.Variants), State: "pending", product: item}
		if source != "" {
			if !validSourceID(item.SourceID) || sourceIDs[item.SourceID] {
				return nil, catalog.Invalid("payload", fmt.Sprintf(lang.Get(ctx, "Product %d: enter a valid source_id that is unique within the source."), i+1))
			}
			sourceIDs[item.SourceID] = true
			receipt, err := findReceipt(ctx, source, item.SourceID)
			if err != nil {
				return nil, err
			}
			if receipt != nil {
				row.State, row.ProductID = "skipped", receipt.ProductID
				result = append(result, row)
				continue
			}
		} else if item.SourceID != "" {
			return nil, catalog.Invalid("payload", lang.Get(ctx, "Choose a source to import rows with a source_id."))
		}
		var err error
		if modelsSeen[item.Model] || slugs[item.Slug] {
			err = catalog.Invalid("model", lang.Get(ctx, "Duplicate model code or URL in the file."))
		} else {
			row.plan, err = planProduct(ctx, item, skus, canReadMedia)
		}
		if err != nil {
			problem, invalid := importProblem(ctx, err)
			if !invalid {
				return nil, err
			}
			if source == "" {
				return nil, catalog.Invalid("payload", fmt.Sprintf(lang.Get(ctx, "Product %d (%s), %s"), i+1, item.Model, problem))
			}
			row.State, row.Problem = "failed", problem
		} else {
			modelsSeen[item.Model], slugs[item.Slug] = true, true
			for _, variant := range row.plan.Variants {
				skus[variant["sku"].(string)] = true
			}
		}
		result = append(result, row)
	}
	return result, nil
}

var ErrProductLimit = errors.New(catalog.ProductLimitMessage)

func CreateReviewed(ctx context.Context, rows []ReviewRow) error {
	for _, row := range rows {
		if _, err := createProduct(ctx, row.plan); err != nil {
			if errors.Is(err, ErrProductLimit) {
				return catalog.Invalid("payload", lang.Get(ctx, catalog.ProductLimitMessage))
			}
			return err
		}
	}
	return nil
}

func createProduct(ctx context.Context, plan productPlan) (int64, error) {
	now := date.Now(ctx)
	plan.Values["created_at"], plan.Values["updated_at"] = now, now
	id, err := products.InsertGetID(ctx, plan.Values)
	if catalog.Constraint(err) == "shop_limit_products" {
		return 0, ErrProductLimit
	}
	if err != nil {
		return 0, err
	}
	if err := catalog.ReplaceCategoryIDs(ctx, id, plan.Product.CategoryIDs); err != nil {
		return 0, err
	}
	if err := catalog.SaveProductOptions(ctx, id, plan.Product.OptionIDs); err != nil {
		return 0, err
	}
	for code, value := range plan.Product.Translations {
		if code == "en" {
			return 0, catalog.Invalid("locale", lang.Get(ctx, "Use the English field."))
		}
		if err := catalog.SaveTranslation(ctx, id, code, &value); err != nil {
			return 0, err
		}
	}
	if err := catalog.SaveProductContent(ctx, id, plan.Product.English, plan.Product.Gallery, plan.Images); err != nil {
		return 0, err
	}
	if len(plan.Variants) == 0 {
		return id, nil
	}
	for _, values := range plan.Variants {
		values["product_id"], values["created_at"], values["updated_at"] = id, now, now
	}
	if err := variants.Insert(ctx, plan.Variants...); err != nil {
		return 0, err
	}
	created, err := variants.WhereEq("product_id", id).Select("id", "sku").Get[struct {
		ID  int64  `json:"id"`
		SKU string `json:"sku"`
	}](ctx)
	if err != nil {
		return 0, err
	}
	ids := make(map[string]int64, len(created))
	for _, variant := range created {
		ids[variant.SKU] = variant.ID
	}
	var values []db.Values
	for _, variant := range plan.Product.Variants {
		variantID := ids[strings.ToUpper(strings.TrimSpace(variant.SKU))]
		for _, valueID := range variant.ValueIDs {
			values = append(values, db.Values{"variant_id": variantID, "value_id": valueID})
		}
	}
	if len(values) > 0 {
		if err := db.Table("catalog_variant_values").Insert(ctx, values...); err != nil {
			return 0, err
		}
	}
	return id, nil
}

func planProduct(ctx context.Context, item Product, skus map[string]bool, canReadMedia bool) (productPlan, error) {
	item.CategoryIDs = catalog.CategorySet(item.CategoryIDs, item.LegacyCategoryID)
	row := productPlan{Product: item}
	if !catalog.ValidCode(item.Model) || !catalog.ValidSlug(item.Slug) {
		return row, catalog.Invalid("model", lang.Get(ctx, "Enter a valid model code and product URL."))
	}
	exists, err := products.WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereEq("model", item.Model).OrWhere("slug", "=", item.Slug)
	}).Exists(ctx)
	if err != nil {
		return row, err
	}
	if exists {
		return row, catalog.Invalid("model", lang.Get(ctx, "A product with this code or URL already exists."))
	}
	if err := catalog.ValidateProductOptions(ctx, 0, nil, item.OptionIDs); err != nil {
		return row, err
	}
	form := catalog.ProductFields{Translation: item.Translation, Model: item.Model, Slug: item.Slug, Price: item.Price, Stock: item.Stock, Status: models.CatalogDraft,
		ManageStock: true, CategoryIDs: item.CategoryIDs, BrandID: item.BrandID, TaxClassID: item.TaxClassID, MinimumQuantity: item.MinimumQuantity,
		Packs: item.Packs, Gallery: item.Gallery, English: item.English}
	if item.ImageKey != nil {
		form.ImageKey.Value = item.ImageKey
		form.ImageKey.Present = true
	}
	row.Values, err = form.Validate(ctx, 0, len(item.OptionIDs) > 0, false)
	if err != nil {
		return row, err
	}
	row.Images, err = form.ValidateImages(ctx, models.CatalogProduct{}, canReadMedia)
	if err != nil {
		return row, err
	}
	for key, value := range row.Images["image_key"].Columns() {
		row.Values[key] = value
	}
	if len(item.Variants) > 2000 {
		return row, catalog.Invalid("variants", lang.Get(ctx, "You can import up to 2000 variants per product."))
	}
	combinations, itemSKUs := map[string]bool{}, map[string]bool{}
	for _, variant := range item.Variants {
		sku := strings.ToUpper(strings.TrimSpace(variant.SKU))
		if !catalog.ValidCode(sku) || skus[sku] || itemSKUs[sku] {
			return row, catalog.Invalid("variants.sku", lang.Get(ctx, "The SKU is invalid or duplicated in the file."))
		}
		itemSKUs[sku] = true
		record, err := planVariant(ctx, item.OptionIDs, variant, sku, combinations, canReadMedia)
		if err != nil {
			return row, err
		}
		row.Variants = append(row.Variants, record)
	}
	return row, nil
}

func planVariant(ctx context.Context, options []int64, variant Variant, sku string, combinations map[string]bool, canReadMedia bool) (db.Values, error) {
	exists, err := variants.WhereEq("sku", sku).Exists(ctx)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, catalog.Invalid("variants.sku", fmt.Sprintf(lang.Get(ctx, "SKU %s already exists."), sku))
	}
	if err := catalog.CheckVariantValues(ctx, options, variant.ValueIDs); err != nil {
		return nil, err
	}
	combination, _ := json.Marshal(variant.ValueIDs)
	if combinations[string(combination)] {
		return nil, catalog.Invalid("variants.value_ids", lang.Get(ctx, "Duplicate combination in the file."))
	}
	combinations[string(combination)] = true
	price, ok := catalog.PriceCents(variant.Price)
	if !ok {
		return nil, catalog.Invalid("variants.price", fmt.Sprintf(lang.Get(ctx, "Enter a valid price for %s."), sku))
	}
	if variant.Stock < 0 || variant.Stock > catalog.MaxQuantity {
		return nil, catalog.Invalid("variants.stock", fmt.Sprintf(lang.Get(ctx, "Enter a valid stock quantity for %s."), sku))
	}
	reference, ok := media.ParseReference(variant.ImageKey, catalog.ValidImage)
	if !ok {
		return nil, catalog.Invalid("variants.image_key", fmt.Sprintf(lang.Get(ctx, "Enter a valid image for %s."), sku))
	}
	if reference.MediaID != nil && !canReadMedia {
		return nil, auth.Allow(false)
	}
	if err := media.CheckReferences(ctx, map[string]media.Reference{"variants.image_key": reference}); err != nil {
		return nil, err
	}
	values := reference.Columns()
	values["sku"], values["price_cents"], values["stock"], values["active"], values["value_ids"] = sku, price, variant.Stock, variant.Active, db.NewJSON(variant.ValueIDs)
	return values, nil
}

func importProblem(ctx context.Context, err error) (string, bool) {
	if db.IsUniqueViolation(err) {
		return lang.Get(ctx, "A model code, URL or SKU already exists."), true
	}
	var invalid *web.InputError
	if errors.As(err, &invalid) && len(invalid.Fields) > 0 && len(invalid.Fields[0].Messages) > 0 {
		return invalid.Fields[0].Field + " · " + invalid.Fields[0].Messages[0], true
	}
	return "", false
}
