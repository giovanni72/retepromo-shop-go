package seo

import (
	"app/support/shoplocale"
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/storecontent"
	"app/support/storefront"
)

type selection struct {
	Kind   string `json:"kind"`
	Locale string `json:"locale"`
	Slug   string `json:"slug"`
}
type template struct {
	LocalSlug      string `json:"local_slug" db:"local_slug"`
	ExcludeMissing bool   `json:"exclude_missing" db:"exclude_missing"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Revision       int64  `json:"revision"`
}
type input struct {
	LocalSlug      string `json:"local_slug" db:"local_slug"`
	ExcludeMissing bool   `json:"exclude_missing" db:"exclude_missing"`
	Kind           string `json:"kind"`
	Locale         string `json:"locale"`
	Slug           string `json:"slug"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Revision       int64  `json:"revision"`
	Target         int64  `json:"target"`
}

func (s selection) target(ctx context.Context, lock bool) (int64, error) {
	table := map[string]string{"products": "catalog_products", "brands": "catalog_brands", "catalog": "catalog_categories"}[s.Kind]
	l, err := shoplocale.Load(ctx)
	if err != nil {
		return 0, err
	}
	if table == "" || !l.Available(s.Locale) {
		return 0, catalog.Invalid("kind", lang.Get(ctx, "Select type and language."))
	}
	if s.Slug == "" {
		return 0, nil
	}
	if !catalog.ValidSlug(s.Slug) {
		return 0, catalog.Invalid("slug", lang.Get(ctx, "Indicates only slug."))
	}
	query := db.Table(table).WhereEq("slug", s.Slug).Select("id")
	if lock {
		query = query.LockForUpdate()
	}
	return query.First[int64](ctx)
}

func Edit(r *web.Request) *web.Response {
	s, err := r.Query[selection]()
	if err != nil {
		return web.Fail(err)
	}
	if s.Kind == "" {
		s.Kind = "products"
	}
	if s.Locale == "" {
		s.Locale = "it"
	}
	id, err := s.target(r, false)
	if err != nil {
		var missing *db.NotFoundError
		if errors.As(err, &missing) || s.Slug != "" && !catalog.ValidSlug(s.Slug) {
			inertia.Flash(r, "toast", lang.Get(r, "Check the section and address of the page."))
			return web.Redirect("/admin/marketing/seo")
		}
		return web.Fail(err)
	}
	rows, err := db.Table("store_seo").WhereEq("kind", s.Kind).WhereEq("locale", s.Locale).WhereEq("target", id).Select("title", "description", "revision", "local_slug", "exclude_missing").Get[template](r)
	if err != nil {
		return web.Fail(err)
	}
	var t template
	if len(rows) > 0 {
		t = rows[0]
	}
	identity, err := storecontent.LoadIdentity(r)
	if err != nil {
		return web.Fail(err)
	}
	diagnostics, err := audit(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/SEO", inertia.Props{
		"selection": s, "target": id, "record": t, "diagnostics": diagnostics,
		"store": identity.Name, "origin": storefront.Origin(r),
		"indexing":    identity.IndexingEnabled != nil && *identity.IndexingEnabled,
		"maintenance": identity.MaintenanceEnabled != nil && *identity.MaintenanceEnabled,
	}).WithHeader("Cache-Control", "no-store")
}

var placeholder = regexp.MustCompile(`\{[^{}]*\}`)

func Update(r *web.Request) *web.Response {
	data, err := r.Bind[input]()
	if err != nil {
		return web.Fail(err)
	}
	if strings.ContainsRune(data.Title, 0) || strings.ContainsRune(data.Description, 0) {
		return web.Invalid("title", lang.Get(r, "Remove the control characters."))
	}
	if data.Revision < 0 || utf8.RuneCountInString(data.Title) > 120 || utf8.RuneCountInString(data.Description) > 320 {
		return web.Invalid("title", lang.Get(r, "Check length and revision."))
	}
	for _, field := range []string{data.Title, data.Description} {
		for _, token := range placeholder.FindAllString(field, -1) {
			if token == "{nome}" || token == "{negozio}" || token == "{marchio}" && data.Kind != "catalog" || token == "{prodotto}" && data.Kind == "products" || token == "{categoria}" && data.Kind == "catalog" {
				continue
			}
			return web.Invalid("title", lang.Get(r, "Variable not available for this model."))
		}
		if strings.ContainsAny(placeholder.ReplaceAllString(field, ""), "{}") {
			return web.Invalid("title", lang.Get(r, "Check the tiers of variables."))
		}
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.SettingsWrite); err != nil {
			return err
		}
		id, err := (selection{Kind: data.Kind, Locale: data.Locale, Slug: data.Slug}).target(ctx, true)
		if err != nil {
			return err
		}
		stale := catalog.Invalid("revision", lang.Get(r, "The page has changed. Reload before saving."))
		if id != data.Target {
			return stale
		}
		if data.LocalSlug != "" {
			if data.Kind != "products" || id == 0 || !catalog.ValidSlug(data.LocalSlug) {
				return catalog.Invalid("slug", lang.Get(r, "Indicates only slug."))
			}
			n, e := db.Exec(ctx, `INSERT INTO product_local_slugs(slug,product_id) VALUES(?,?) ON CONFLICT(slug) DO UPDATE SET product_id=excluded.product_id WHERE product_local_slugs.product_id=excluded.product_id`, data.LocalSlug, id)
			if db.IsUniqueViolation(e) {
				return catalog.Invalid("slug", lang.Get(r, "Check the section and address of the page."))
			}
			if e != nil {
				return e
			}
			affected, e := n.RowsAffected()
			if e != nil {
				return e
			}
			if affected != 1 {
				return stale
			}
		}
		var count int64
		if data.Revision == 0 {
			result, e := db.Exec(ctx, `INSERT INTO store_seo(kind,locale,target,title,description,local_slug,exclude_missing) VALUES(?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`, data.Kind, data.Locale, id, data.Title, data.Description, data.LocalSlug, data.ExcludeMissing)
			if e != nil {
				return e
			}
			count, err = result.RowsAffected()
		} else {
			count, err = db.Table("store_seo").WhereEq("kind", data.Kind).WhereEq("locale", data.Locale).WhereEq("target", id).WhereEq("revision", data.Revision).Update(ctx, db.Values{"local_slug": data.LocalSlug, "exclude_missing": data.ExcludeMissing, "title": data.Title, "description": data.Description, "revision": db.Raw("revision + 1")})
		}
		if err != nil {
			return err
		}
		if count != 1 {
			return stale
		}
		return nil
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Save SEO settings."))
	return web.Redirect("/admin/marketing/seo?" + url.Values{"kind": {data.Kind}, "locale": {data.Locale}, "slug": {data.Slug}}.Encode())
}

type report struct {
	Products   int    `json:"products"`
	Missing    int    `json:"missing"`
	Duplicates int    `json:"duplicates"`
	Images     int    `json:"images"`
	Hidden     int    `json:"hidden"`
	Sample     string `json:"sample"`
}

func audit(ctx context.Context) (report, error) {
	visible, args, err := catalog.PublicProducts.Select("id", "slug", "name", "seo_title", "seo_description").SelectRaw(storefront.ImageColumn).ToSQL(ctx)
	if err != nil {
		return report{}, err
	}
	return db.SelectOne[report](ctx, `WITH visible AS (`+visible+`), titles AS (
 SELECT *,count(*) OVER(PARTITION BY lower(trim(coalesce(nullif(seo_title,''),name)))) AS repeats FROM visible)
 SELECT count(*) AS products,count(*) FILTER(WHERE trim(seo_description)='') AS missing,
 count(*) FILTER(WHERE repeats>1) AS duplicates,count(*) FILTER(WHERE image='') AS images,
 (SELECT count(*) FROM catalog_products)-count(*) AS hidden,coalesce(min(slug),'') AS sample FROM titles`, args...)
}
