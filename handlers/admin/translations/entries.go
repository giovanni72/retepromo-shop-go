package translations

import (
	"context"
	"net/url"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/shoplocale"
)

type Entries struct{}
type directory struct {
	table, source, id, secondary string
	read, write                  adminaccess.Permission
	description                  bool
}

var directories = map[string]directory{
	"categories":     {"catalog_categories", "name", "id", "", adminaccess.CategoriesRead, adminaccess.CategoriesWrite, true},
	"brands":         {"catalog_brands", "name", "id", "", adminaccess.BrandsRead, adminaccess.BrandsWrite, true},
	"options":        {"catalog_options", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"values":         {"catalog_option_values", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"groups":         {"catalog_attribute_groups", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"attributes":     {"catalog_attributes", "name", "id", "", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
	"specifications": {"catalog_product_attributes", "value", "product_id", "attribute_id", adminaccess.ProductsRead, adminaccess.ProductsWrite, false},
}

type EntrySelection struct {
	Kind   string `json:"kind"`
	Locale string `json:"locale"`
	Search string `json:"search"`
	Page   int    `json:"page"`
}
type LocalizedEntry struct {
	ID          int64  `json:"id"`
	Secondary   int64  `json:"secondary"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type entryRow struct {
	LocalizedEntry
	Source   string `json:"source"`
	Original string `json:"original"`
}
type entryInput struct {
	EntrySelection
	LocalizedEntry
}

const entriesPath = "/admin/settings/translations/entries"

func (s EntrySelection) valid(l shoplocale.Languages) bool {
	return l.Available(s.Locale) && s.Locale != "it" && s.Locale != "en" && s.Page >= 0 && s.Page <= 100000 && len(s.Search) <= 200
}
func (Entries) Index(r *web.Request) *web.Response {
	s, err := r.Query[EntrySelection]()
	if err != nil {
		return web.Fail(err)
	}
	l, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	role := adminaccess.Current(r)
	kinds := map[string]bool{}
	for k, d := range directories {
		if role.Has(d.read) {
			kinds[k] = role.Has(d.write) && role.Has(adminaccess.SettingsWrite)
		}
	}
	d, ok := directories[s.Kind]
	if !ok || !s.valid(l) || !role.Has(d.read) {
		return web.Abort(404)
	}
	secondary, original := "0", "''"
	if d.secondary != "" {
		secondary = d.secondary
	}
	if d.description {
		original = "description"
	}
	q := db.Table(d.table).SelectRaw(d.id+" AS id,"+secondary+" AS secondary,xmin::text AS version,"+d.source+" AS source,"+original+" AS original,COALESCE(localized_text->?->>'name','') AS name,COALESCE(localized_text->?->>'description','') AS description", s.Locale, s.Locale)
	if s.Search != "" {
		q = q.WhereRaw("strpos(lower("+d.source+"),lower(?))>0 OR "+d.id+"::text=?", s.Search, s.Search)
	}
	q = q.OrderBy(d.id)
	if d.secondary != "" {
		q = q.OrderBy(d.secondary)
	}
	rows, err := q.Limit(21).Offset(20 * s.Page).Get[entryRow](r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Settings/EntryTranslations", inertia.Props{"filters": s, "kinds": kinds, "rows": rows[:min(20, len(rows))], "more": len(rows) > 20, "languageNames": l.Names(true, false)})
}
func (Entries) Update(r *web.Request) *web.Response {
	in, err := r.Bind[entryInput]()
	if err != nil {
		return web.Fail(err)
	}
	l, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	d, ok := directories[in.Kind]
	if !ok || !in.EntrySelection.valid(l) || !adminaccess.Current(r).Has(d.read) || !adminaccess.Current(r).Has(d.write) {
		return web.Abort(403)
	}
	if len(in.Name) > 500 || len(in.Description) > 16000 || !d.description && in.Description != "" || in.ID <= 0 || in.Version == "" {
		return web.Invalid("name", "Verifica il testo e la versione.")
	}
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, models.CurrentUser(r), d.write)
		if err != nil {
			return err
		}
		if !role.Has(adminaccess.SettingsWrite) || !role.Has(d.read) {
			return catalog.Invalid("name", "Permessi insufficienti.")
		}
		q := db.Table(d.table).WhereEq(d.id, in.ID).WhereRaw("xmin::text=?", in.Version)
		if d.secondary != "" {
			q = q.WhereEq(d.secondary, in.Secondary)
		}
		data := db.Values{"localized_text": db.Raw("localized_text - ?::text", in.Locale)}
		if in.Name != "" || in.Description != "" {
			data["localized_text"] = db.Raw("localized_text || jsonb_build_object(?::text,jsonb_build_object('name',?::text,'description',?::text))", in.Locale, in.Name, in.Description)
		}
		n, err := q.Update(ctx, data)
		if err == nil && n != 1 {
			return catalog.Invalid("name", "Voce modificata. Ricarica la pagina.")
		}
		return err
	})
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(entriesPath + "?" + url.Values{"locale": {in.Locale}, "kind": {in.Kind}, "page": {strconv.Itoa(in.Page)}, "search": {in.Search}}.Encode())
}
