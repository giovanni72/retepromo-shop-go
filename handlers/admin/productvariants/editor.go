package productvariants

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/media"
)

func Create(r *web.Request) *web.Response {
	productID, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	return renderEditor(r, productID, 0, nil, nil)
}

func Edit(r *web.Request) *web.Response {
	productID, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	variantID, err := r.PathInt("variant")
	if err != nil {
		return web.Fail(err)
	}
	if variantID <= 0 {
		return web.Abort(http.StatusNotFound)
	}
	return renderEditor(r, productID, variantID, nil, nil)
}

func renderEditor(r *web.Request, productID, variantID int64, draft *variantForm, issues validation.Errors) *web.Response {
	ctx := db.Writer(r)
	product, err := db.Table("catalog_products").Find[models.CatalogProduct](ctx, productID)
	if err != nil {
		return web.Fail(err)
	}
	var existing *models.CatalogVariant
	if variantID != 0 {
		row, err := variants.WhereEq("product_id", productID).Find[models.CatalogVariant](ctx, variantID)
		if err != nil {
			return web.Fail(err)
		}
		existing = &row
	}
	axes, err := productAxes(ctx, productID)
	if err != nil {
		return web.Fail(err)
	}
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}
	filters, err := readFilters(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	props := inertia.Props{
		"priceMode": settings.PriceMode, "currency": settings.Currency, "product": product, "axes": axes,
		"editor": true, "variant": existing, "filters": filters, "pageSizes": pageSizes, "csrfToken": r.Session().Token(),
	}
	if draft != nil {
		stale := draft.ProductStockRevision == nil || *draft.ProductStockRevision != product.StockRevision ||
			draft.PriceMode != settings.PriceMode || draft.Currency != settings.Currency ||
			(existing != nil && (draft.Revision == nil || *draft.Revision != existing.Revision))
		if stale && len(issues) == 0 {
			issues.Add("revision", "La variante o le impostazioni del prodotto sono cambiate. Riapri la scheda prima di continuare.")
		}
		props["stale"] = stale
		if !stale && draft.Action != "" {
			if err := draft.imageAction(r, props); err != nil {
				var invalid *web.InputError
				if !errors.As(err, &invalid) {
					return web.Fail(err)
				}
				issues = invalid.Fields
			}
		}
		props["draft"], props["editorIssues"] = draft, issues
	}
	response := inertia.Render("Admin/Catalog/Variants", props)
	if len(issues) != 0 {
		return response.WithStatus(http.StatusUnprocessableEntity)
	}
	return response
}

func (draft *variantForm) imageAction(r *web.Request, props inertia.Props) error {
	if draft.Action == "image-clear" {
		draft.ImageKey = validation.Sometimes[*string]{Present: true}
		return nil
	}
	if err := adminaccess.Require(r, adminaccess.MediaRead); err != nil {
		return err
	}
	images, err := media.ImageChoices(r, draft.ImageSearch)
	if err != nil {
		return err
	}
	props["imageCandidates"] = images
	if draft.Action == "image-search" {
		return nil
	}
	action, value, _ := strings.Cut(draft.Action, ":")
	if action != "image-main" {
		return catalog.Invalid("image_key", lang.Get(r, "Choose a valid action."))
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || !slices.ContainsFunc(images, func(row media.ImageChoice) bool { return row.ID == id }) {
		return catalog.Invalid("image_key", lang.Get(r, "Look for the image again in the library."))
	}
	key := fmt.Sprintf("media:%d", id)
	draft.ImageKey = validation.Sometimes[*string]{Value: &key, Present: true}
	return nil
}
