package productbatches

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
)

const productsURL = "/admin/catalog/products"
const expiredSelection = "The selection expired. Choose the products again."

type selectionPreview struct {
	Products []selectedProduct `json:"products"`
	ReturnTo string            `json:"return_to"`
}

type previewProduct struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Model  string `json:"model"`
	Status string `json:"status"`
}

type categoryChoice struct {
	ID     int64  `json:"id"`
	Path   string `json:"path"`
	Active bool   `json:"active"`
}

func Store(r *web.Request) *web.Response {
	preview, err := r.Bind[selectionPreview]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := previewRows(db.Writer(r), preview.Products); err != nil {
		return web.Fail(err)
	}
	preview.ReturnTo = listingURL(preview.ReturnTo)
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	code := hex.EncodeToString(raw[:])
	if err := cache.Put(r, previewKey(r, code), preview, 30*time.Minute); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(productsURL + "/bulk?preview=" + code)
}

func Show(r *web.Request) *web.Response {
	filter, err := r.Query[struct {
		Preview string `json:"preview"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	code := filter.Preview
	preview, found, err := loadPreview(r, code)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return expiredPreview(r)
	}
	rows, err := previewRows(db.Writer(r), preview.Products)
	var changed string
	if err != nil {
		if invalid, ok := errors.AsType[*web.InputError](err); ok {
			changed = invalid.Fields[0].Messages[0]
		} else {
			return web.Fail(err)
		}
	}
	categories, err := categoryChoices(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Catalog/ProductBatch", inertia.Props{
		"preview": code, "products": rows, "count": len(preview.Products),
		"returnTo": preview.ReturnTo, "categories": categories, "selectionError": changed,
	})
}

func loadPreview(r *web.Request, code string) (selectionPreview, bool, error) {
	if len(code) != 32 {
		return selectionPreview{}, false, nil
	}
	if _, err := hex.DecodeString(code); err != nil {
		return selectionPreview{}, false, nil
	}
	return cache.Get[selectionPreview](r, previewKey(r, code))
}

func expiredPreview(r *web.Request) *web.Response {
	inertia.Flash(r, "toast", lang.Get(r, expiredSelection))
	return web.Redirect(productsURL)
}

func previewKey(r *web.Request, code string) string {
	return "catalog:product-batch:" + adminaccess.SessionBinding(r, models.CurrentUser(r)) + ":" + code
}

func listingURL(raw string) string {
	if len(raw) > 4096 || strings.Contains(raw, "#") || strings.ContainsFunc(raw, unicode.IsControl) {
		return productsURL
	}
	target, err := url.ParseRequestURI(raw)
	if err != nil || target.IsAbs() || target.Host != "" || target.EscapedPath() != productsURL {
		return productsURL
	}
	return target.RequestURI()
}

func previewRows(ctx context.Context, selected []selectedProduct) ([]previewProduct, error) {
	ids, revisions, err := selection(ctx, selected)
	if err != nil {
		return nil, err
	}
	rows, err := products.WhereIn("id", ids).Select("id", "name", "model", "status", "revision").
		OrderByRaw("lower(name)").OrderBy("id").Get[models.CatalogProduct](ctx)
	if err != nil {
		return nil, err
	}
	if err := checkSelection(ctx, rows, revisions); err != nil {
		return nil, err
	}
	summary := make([]previewProduct, 0, len(rows))
	for _, row := range rows {
		summary = append(summary, previewProduct{ID: row.ID, Name: row.Name, Model: row.Model, Status: row.Status})
	}
	return summary, nil
}

func categoryChoices(ctx context.Context) ([]categoryChoice, error) {
	return db.Select[categoryChoice](ctx, `
		WITH RECURSIVE ranked AS (
			SELECT id, parent_id, name, active,
				row_number() OVER (PARTITION BY parent_id ORDER BY sort_order, lower(name), id) AS rank
			FROM catalog_categories
		), tree AS (
			SELECT id, name::text AS path, active, ARRAY[rank] AS ordering FROM ranked WHERE parent_id IS NULL
			UNION ALL
			SELECT child.id, parent.path || ' / ' || child.name, child.active, parent.ordering || child.rank
			FROM ranked child JOIN tree parent ON child.parent_id = parent.id
		)
		SELECT id, path, active FROM tree ORDER BY ordering`)
}
