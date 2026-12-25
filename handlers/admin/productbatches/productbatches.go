package productbatches

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgconn"
	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/fiscal"
	"app/support/operationlog"
)

// JSON counts the array element, ID and revision separately.
const FieldLimit = 3*catalog.ProductBatchLimit + 6

var products = db.Table("catalog_products")

type selectedProduct struct {
	ID       int64  `json:"id"`
	Revision *int64 `json:"revision"`
}

type bulkForm struct {
	Products         []selectedProduct `json:"products"`
	Preview          string            `json:"preview"`
	Status           string            `json:"status"`
	CategoryIDs      []int64           `json:"category_ids"`
	LegacyCategoryID *int64            `json:"category_id"`
	Delete           bool              `json:"delete"`
	Confirm          bool              `json:"confirm"`
}

func Update(r *web.Request) *web.Response {
	var form bulkForm
	if err := r.BindInto(&form); err != nil {
		return web.Fail(err)
	}
	form.CategoryIDs = catalog.CategorySet(form.CategoryIDs, form.LegacyCategoryID)
	var returnTo string
	if form.Preview != "" {
		if len(form.Products) != 0 {
			return web.Invalid("products", lang.Get(r, "Use the list selection."))
		}
		preview, found, err := loadPreview(r, form.Preview)
		if err != nil {
			return web.Fail(err)
		}
		if !found {
			return web.Invalid("products", lang.Get(r, expiredSelection))
		}
		form.Products, returnTo = preview.Products, preview.ReturnTo
	}
	if err := form.validateAction(r); err != nil {
		return web.Fail(err)
	}
	ids, revisions, err := selection(r, form.Products)
	if err != nil {
		return web.Fail(err)
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsBulk)
		if err != nil {
			return err
		}
		if form.Delete && !role.Has(adminaccess.ProductsDelete) {
			return auth.Allow(false)
		}
		if _, err := fiscal.Lock(ctx); err != nil {
			return err
		}
		rows, err := products.WhereIn("id", ids).OrderBy("id").LockForUpdate().Get[models.CatalogProduct](ctx)
		if err != nil {
			return err
		}
		if err := checkSelection(ctx, rows, revisions); err != nil {
			return err
		}
		if form.Delete {
			_, err := products.WhereIn("id", ids).Delete(ctx)
			return err
		}
		for _, row := range rows {
			if err := applyBulkChange(ctx, form, row); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if failure, ok := errors.AsType[*pgconn.PgError](err); ok && failure.Code == "23503" && form.Delete {
			return web.Invalid("action", lang.Get(r, "At least one selected product is still in use and cannot be eliminated."))
		}
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", fmt.Sprintf(lang.Get(r, "Products successfully processed: %d."), len(ids)))
	if returnTo != "" {
		return web.Redirect(returnTo)
	}
	return web.Back()
}

func (form bulkForm) validateAction(ctx context.Context) error {
	if (form.Delete && (form.Status != "" || len(form.CategoryIDs) > 0)) || (!form.Delete && form.Status == "" && len(form.CategoryIDs) == 0) {
		return catalog.Invalid("action", lang.Get(ctx, "Choose an action. Delete products separately."))
	}
	if form.Status != "" && form.Status != models.CatalogDraft && form.Status != models.CatalogPublished {
		return catalog.Invalid("status", lang.Get(ctx, "Choose a valid state."))
	}
	if !form.Confirm {
		return catalog.Invalid("confirm", lang.Get(ctx, "Confirm the actions on the selected products."))
	}
	return nil
}

func selection(ctx context.Context, entries []selectedProduct) ([]int64, map[int64]int64, error) {
	if len(entries) < 1 || len(entries) > catalog.ProductBatchLimit {
		return nil, nil, catalog.Invalid("products", fmt.Sprintf(lang.Get(ctx, "Select between 1 and %d products."), catalog.ProductBatchLimit))
	}
	revisions := make(map[int64]int64, len(entries))
	ids := make([]int64, 0, len(entries))
	for _, entry := range entries {
		_, duplicate := revisions[entry.ID]
		if entry.ID < 1 || entry.Revision == nil || *entry.Revision < 0 || duplicate {
			return nil, nil, catalog.Invalid("products", lang.Get(ctx, "Invalid product selection."))
		}
		ids = append(ids, entry.ID)
		revisions[entry.ID] = *entry.Revision
	}
	slices.Sort(ids)
	return ids, revisions, nil
}

func checkSelection(ctx context.Context, rows []models.CatalogProduct, revisions map[int64]int64) error {
	if len(rows) != len(revisions) {
		return catalog.Invalid("products", lang.Get(ctx, "A selected product is no longer available."))
	}
	for _, row := range rows {
		if revisions[row.ID] != row.Revision {
			return catalog.Invalid("products", fmt.Sprintf(lang.Get(ctx, "Product %s has changed. Reload the list."), row.Model))
		}
	}
	return nil
}

func applyBulkChange(ctx context.Context, form bulkForm, row models.CatalogProduct) error {
	status := row.Status
	if form.Status != "" {
		status = form.Status
	}
	ids, err := catalog.CategoryIDs(ctx, row.ID)
	if err != nil {
		return err
	}
	ids = catalog.CategorySet(append(ids, form.CategoryIDs...), nil)
	validationForm := catalog.ProductFields{CategoryIDs: ids, BrandID: row.BrandID, TaxClassID: row.TaxClassID}
	if err := catalog.ValidateProductReferences(ctx, &validationForm, status == models.CatalogPublished); err != nil {
		var invalid *web.InputError
		if errors.As(err, &invalid) && len(invalid.Fields) > 0 && len(invalid.Fields[0].Messages) > 0 {
			return catalog.Invalid("action", row.Model+" · "+invalid.Fields[0].Messages[0])
		}
		return err
	}
	if status == models.CatalogPublished {
		configured, err := db.Table("catalog_product_options").WhereEq("product_id", row.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if configured {
			if err := catalog.ValidatePublicationVariants(ctx, row.ID); err != nil {
				var invalid *web.InputError
				if errors.As(err, &invalid) {
					return catalog.Invalid("action", row.Model+" · "+lang.Get(ctx, "At least one active variant is required."))
				}
				return err
			}
		}
	}
	if _, err := products.WhereEq("id", row.ID).Update(ctx, db.Values{"status": status, "revision": row.Revision + 1, "updated_at": date.Now(ctx)}); err != nil {
		return err
	}
	if len(form.CategoryIDs) == 0 {
		return nil
	}
	return catalog.ReplaceCategoryIDs(ctx, row.ID, ids)
}
