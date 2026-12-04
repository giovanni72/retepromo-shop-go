package products

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"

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

var products = db.Table("catalog_products")

type ProductForm struct {
	catalog.ProductFields
	SecondaryCategoryIDs *[]int64                  `json:"category_ids"`
	Attributes           *[]catalog.AttributeValue `json:"attributes"`
	RelatedIDs           *[]int64                  `json:"related_ids"`
	RelatedMode          *string                   `json:"related_mode"`
	Currency             string                    `json:"currency"`
	PriceMode            string                    `json:"price_mode"`
	Revision             *int64                    `json:"revision"`
	OptionIDs            *[]int64                  `json:"option_ids"`
}

type variantCommerce struct {
	Count        int64  `json:"-"`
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
	options, err := catalog.Options(r, nil, false)
	if err != nil {
		return web.Fail(err)
	}
	optionIDs, gallery := []int64{}, []string{}
	english := catalog.Translation{}
	var count int64
	var commerce *variantCommerce
	var publicURL string
	attributes := []catalog.AttributeValue{}
	secondary := []int64{}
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
		secondary, err = catalog.SecondaryCategories(r, product.ID)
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
		summary, err := db.Table("catalog_variants").WhereEq("product_id", product.ID).
			SelectRaw(`count(*) AS count, min(price_cents) FILTER (WHERE active) AS minimum_price,
				max(price_cents) FILTER (WHERE active) AS maximum_price, coalesce(sum(stock) FILTER (WHERE active), 0) AS stock`).
			First[variantCommerce](ctx)
		if err != nil {
			return web.Fail(err)
		}
		count = summary.Count
		if len(optionIDs) != 0 {
			commerce = &summary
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
		english, err = db.Table("catalog_products_translations").WhereEq("entity_id", product.ID).
			WhereEq("locale", "en").First[catalog.Translation](r)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return web.Fail(err)
		}
	}
	props := inertia.Props{
		"priceMode": settings.PriceMode, "currency": settings.Currency, "product": product, "references": references, "options": options,
		"categoryIds": secondary, "attributes": attributes, "attributeDefinitions": definitions, "attributeGroups": groups, "related": related, "optionIds": optionIDs, "variantCount": count, "gallery": gallery, "english": english,
		"variantCommerce": commerce, "publicUrl": publicURL, "csrfToken": r.Session().Token(),
		"section": editorSection(r.URL.Query().Get("section")),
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
	productID := id
	err := operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite)
		if err != nil {
			return err
		}
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if err := settings.CheckCurrency(form.Currency); err != nil {
			return err
		}
		if form.PriceMode != "" && form.PriceMode != settings.PriceMode {
			return catalog.Invalid("price_mode", "La modalità IVA dei prezzi è cambiata. Ricarica la scheda e ricontrolla l’importo.")
		}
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
		if err := catalog.ValidateProductOptions(ctx, id, previousOptions, optionIDs); err != nil {
			return err
		}
		variable := len(optionIDs) != 0
		wasVariable := len(previousOptions) != 0
		values, err := form.Validate(ctx, id, variable, wasVariable)
		if err != nil {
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
				return catalog.Invalid("related_mode", "Scegli una modalità di suggerimento valida.")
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
		if err := catalog.SaveSecondaryCategories(ctx, productID, form.CategoryID, form.SecondaryCategoryIDs); err != nil {
			return err
		}
		if err := catalog.SaveProductDetails(ctx, productID, form.Attributes, form.RelatedIDs); err != nil {
			return err
		}
		return catalog.SaveProductContent(ctx, productID, form.English, form.Gallery, images)
	})
	if err != nil {
		switch catalog.Constraint(err) {
		case "catalog_products_model_unique":
			err = catalog.Invalid("model", "Questo codice modello è già presente.")
		case "catalog_products_slug_unique":
			err = catalog.Invalid("slug", "Questo indirizzo è già associato a un prodotto.")
		}
		var invalid *web.InputError
		if input.Native && errors.As(err, &invalid) {
			return previewEditor(r, id, input, invalid.Fields)
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Prodotto salvato.")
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
		return web.Invalid("confirm", "Conferma l’eliminazione del prodotto.")
	}
	if form.Revision == nil {
		return web.Invalid("confirm", "Ricarica la scheda prodotto prima di confermare l’eliminazione.")
	}
	count, err := operationlog.TransactionValue(r, func(ctx context.Context) (int64, error) {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.ProductsWrite); err != nil {
			return 0, err
		}
		return products.WhereEq("id", id).WhereEq("revision", *form.Revision).Delete(ctx)
	})
	if err != nil {
		return web.Fail(err)
	}
	if count == 0 {
		return web.Invalid("confirm", "Il prodotto è già stato rimosso o modificato. Ricarica la pagina.")
	}
	inertia.Flash(r, "toast", "Prodotto eliminato.")
	return web.RedirectRoute("catalog.products")
}
