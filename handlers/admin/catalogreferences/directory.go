package catalogreferences

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
)

type Directory string

const (
	Categories Directory = "categories"
	Brands     Directory = "brands"
	perPage              = 20
)

type directoryFilters struct {
	Search string `json:"q"`
	Status string `json:"status"`
	Page   int    `json:"page"`
}

func readDirectoryFilters(r *web.Request) (directoryFilters, bool) {
	filters, err := r.Query[directoryFilters]()
	filters.Search = strings.TrimSpace(filters.Search)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "q", filters.Search, 120, false, false)
	valid := err == nil && len(invalid) == 0 && filters.Page >= 0 &&
		(filters.Status == "" || filters.Status == "active" || filters.Status == "inactive")
	return filters, valid
}

func (f directoryFilters) params() url.Values {
	params := url.Values{}
	if f.Search != "" {
		params.Set("q", f.Search)
	}
	if f.Status != "" {
		params.Set("status", f.Status)
	}
	if f.Page > 1 {
		params.Set("page", strconv.Itoa(f.Page))
	}
	return params
}

func (f directoryFilters) suffix() string {
	if query := f.params().Encode(); query != "" {
		return "?" + query
	}
	return ""
}

func (d Directory) path() string { return "/admin/catalog/" + string(d) }

type DirectoryRow struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Slug      string  `json:"slug"`
	SortOrder int     `json:"sort_order"`
	Active    bool    `json:"active"`
	ParentID  *int64  `json:"parent_id"`
	LogoKey   *string `json:"logo_key"`
	Context   bool    `json:"context"`
}

const referenceLogoSQL = "CASE WHEN logo_media_id IS NULL THEN logo_key ELSE 'media:' || logo_media_id END AS logo_key"

func (d Directory) Index(r *web.Request) *web.Response {
	if err := adminaccess.Require(r, accessFor(string(d), false)); err != nil {
		return web.Fail(err)
	}
	filters, valid := readDirectoryFilters(r)
	if !valid {
		return web.Abort(400)
	}
	ctx := db.Writer(r)
	page := r.Page(perPage)
	var rows *pagination.Paginator[DirectoryRow]
	var err error
	if d == Categories {
		rows, err = categoryPage(ctx, filters, page)
	} else {
		query := db.Table("catalog_brands").Select("id", "name", "slug", "sort_order", "active").SelectRaw(referenceLogoSQL)
		if filters.Search != "" {
			query = query.WhereRaw("(strpos(lower(name), lower(?)) > 0 OR strpos(slug, lower(?)) > 0)", filters.Search, filters.Search)
		}
		if filters.Status != "" {
			query = query.WhereEq("active", filters.Status == "active")
		}
		rows, err = query.OrderBy("sort_order").OrderByRaw("lower(name)").OrderBy("id").Paginate[DirectoryRow](ctx, page)
	}
	if err != nil {
		return web.Fail(err)
	}
	if rows.CurrentPage() > rows.LastPage() {
		filters.Page = rows.LastPage()
		return web.Redirect(d.path() + filters.suffix())
	}
	template := sync.OnceValues(func() ([]catalog.TemplateCategory, error) {
		if d != Categories || !services.From(r).Managed || !adminaccess.Current(r).Has(adminaccess.CategoriesWrite) {
			return nil, nil
		}
		ctx, cancel := context.WithTimeout(r, 3*time.Second)
		defer cancel()
		return services.From(r).Central.Categories(ctx)
	})
	return inertia.Render("Admin/Catalog/Taxonomy", inertia.Props{
		"centralUnavailable": inertia.Lazy(func(context.Context) (bool, error) {
			_, err := template()
			return err != nil, nil
		}),
		"categoryTemplate": inertia.Lazy(func(context.Context) ([]catalog.TemplateCategory, error) {
			rows, _ := template()
			return rows, nil
		}),
		"copyResult": r.Session().Get("category_copy"),
		"kind":       d, "directoryPath": d.path(), "filters": filters, "querySuffix": filters.suffix(),
		"rows": rows.Appends(filters.params()), "notice": r.Session().Get("taxonomy_notice"),
	})
}

func (d Directory) editorPath(id int64) string {
	if id > 0 {
		return fmt.Sprintf("%s/%d", d.path(), id)
	}
	return d.path() + "/new"
}
