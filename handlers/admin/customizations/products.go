package customizations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"app/models"
	"app/support/catalog"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

type assignment struct {
	CodeID  int64 `json:"code_id"`
	Minimum int   `json:"minimum"`
}

func productPath(id int64) string {
	return fmt.Sprintf("/admin/catalog/products/%d/customizations", id)
}

func EditProduct(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("product"), 10, 64)
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	filter, err := r.Query[struct {
		Code *int64 `json:"code"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	ctx := db.Writer(r)
	p, err := db.Table("catalog_products").WhereIn("id", db.Table("catalog_product_options").Select("product_id")).Find[models.CatalogProduct](ctx, id)
	if err != nil {
		return web.Fail(err)
	}
	a, err := db.Table("product_print_codes").WhereEq("product_id", id).First[assignment](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		a.Minimum = 1
	} else if err != nil {
		return web.Fail(err)
	}
	selected := a.CodeID
	if filter.Code != nil {
		selected = *filter.Code
	}
	codes, err := Codes.entries(ctx)
	if err != nil {
		return web.Fail(err)
	}
	combos, err := combinations(ctx, selected)
	if err != nil {
		return web.Fail(err)
	}
	excluded, err := db.Table("product_print_exclusions").WhereEq("product_id", id).WhereEq("code_id", selected).Pluck[int64](ctx, "combination_id")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/ProductCustomizations", inertia.Props{"productID": id, "productName": p.Name, "revision": p.Revision, "codes": codes, "selected": selected, "assignment": a, "combinations": combos, "excluded": excluded})
}
func UpdateProduct(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("product"), 10, 64)
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	f, err := r.Bind[struct {
		CodeID   *int64  `json:"code_id"`
		Minimum  int     `json:"minimum"`
		Revision *int64  `json:"revision"`
		Excluded []int64 `json:"excluded"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if f.CodeID == nil || *f.CodeID < 0 || (*f.CodeID == 0 && len(f.Excluded) > 0) {
		return web.Invalid("code_id", "Seleziona un codice stampa valido.")
	}
	if *f.CodeID != 0 && (f.Minimum < 1 || f.Minimum > catalog.MaxQuantity) {
		return web.Invalid("minimum", "Inserisci una quantità minima valida.")
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		p, err := catalog.ProductForUpdate(ctx, id)
		if err != nil {
			return err
		}
		axes, err := catalog.OptionIDs(ctx, id)
		if err != nil {
			return err
		}
		if len(axes) == 0 {
			return sql.ErrNoRows
		}
		if f.Revision == nil || *f.Revision != p.Revision {
			return catalog.Invalid("revision", stale)
		}
		if _, err = db.Table("product_print_codes").WhereEq("product_id", id).Delete(ctx); err != nil {
			return err
		}
		if *f.CodeID != 0 {
			if err = db.Table("product_print_codes").Insert(ctx, db.Values{"product_id": id, "code_id": *f.CodeID, "minimum": f.Minimum}); err != nil {
				return err
			}
			for _, combo := range f.Excluded {
				if err = db.Table("product_print_exclusions").Insert(ctx, db.Values{"product_id": id, "code_id": *f.CodeID, "combination_id": combo}); err != nil {
					return err
				}
			}
		}
		_, err = db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"revision": p.Revision + 1})
		return err
	})
	if db.IsUniqueViolation(err) || db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("code_id", "Verifica il codice e le combinazioni escluse per il prodotto.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(productPath(id))
}
