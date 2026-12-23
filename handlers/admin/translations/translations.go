package translations

import (
	"context"
	"encoding/json"
	"fmt"
	"go.laravel.com/lang"
	"net/url"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	texts "app/resources/translations"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/shoplocale"
)

type filters struct {
	Page    int    `json:"page"`
	Locale  string `json:"locale"`
	Area    string `json:"area"`
	Version int64  `json:"version"`
}

type change struct {
	Reviewed     bool     `json:"reviewed"`
	DraftVersion int64    `json:"draftVersion"`
	Action       string   `json:"action"`
	Selected     []string `json:"selected"`
	Locale       string   `json:"locale"`
	Area         string   `json:"area"`
	Revision     *int64   `json:"revision"`
	Data         string   `json:"payload"`
}

type entry struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type revision struct {
	Revision int64     `json:"revision"`
	Actor    int64     `json:"actor"`
	Created  time.Time `json:"created" db:"created_at"`
}

func areas(r *web.Request) []string {
	list := []string{"shop", "storefront", "configurator"}
	if adminaccess.Current(r).Owner() {
		list = append(list, "emails")
		if !services.From(r).Managed {
			list = append(list, "admin")
		}
	}
	return list
}

func Index(r *web.Request) *web.Response {
	f, err := r.Query[filters]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Page == 0 {
		f.Page = 1
	}
	if f.Page < 1 || f.Page > 1000000 {
		return web.Abort(404)
	}
	if f.Locale == "" {
		f.Locale = "it"
	}
	if f.Area == "" {
		f.Area = "shop"
	}
	allowed := areas(r)
	languages, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if !languages.Available(f.Locale) || !slices.Contains(allowed, f.Area) || f.Version < 0 {
		return web.Abort(404)
	}
	standard := texts.Standard()
	current, err := texts.Current(r, f.Locale)
	if err != nil {
		return web.Fail(err)
	}
	additions := map[string]string{}
	if !shoplocale.Dynamic(f.Locale) {
		additions, err = texts.Additions(f.Locale)
	}
	if err != nil {
		return web.Fail(err)
	}
	values := texts.Lines{}
	var latest int64
	coverage := map[string][2]int{}
	for _, area := range allowed {
		var custom texts.Lines
		for _, row := range current {
			if row.Area == area {
				custom = row.Phrases.V
				if area == f.Area {
					latest = row.Revision
					values = custom
				}
			}
		}
		n := 0
		for k := range standard[area] {
			if f.Locale == "it" || f.Locale == "en" || custom[k] != "" || additions[k] != "" {
				n++
			}
		}
		coverage[area] = [2]int{n, len(standard[area])}
	}
	q := db.Table("translation_revisions").WhereEq("locale", f.Locale).WhereEq("area", f.Area)
	history, err := q.Select("revision", "actor", "created_at").OrderByDesc("revision").Limit(30).Get[revision](r)
	if err != nil {
		return web.Fail(err)
	}
	published := values
	if f.Version > 0 {
		row, err := q.WhereEq("revision", f.Version).First[texts.Edition](r)
		if err != nil {
			return web.Fail(err)
		}
		values = texts.Expand(f.Area, row.Phrases.V)
	}
	props := inertia.Props{"area": f.Area, "language": f.Locale, "catalog": standard[f.Area], "coverage": coverage, "additions": additions, "changes": values, "history": history, "revision": latest, "version": f.Version}
	props["published"] = published
	props["fallback"] = languages.Definitions()[f.Locale].Fallback
	if languages.Enabled(f.Locale) && slices.Contains([]string{"shop", "storefront", "configurator"}, f.Area) {
		props["previewURL"] = languages.Path(f.Locale, "/")
	}
	rows, err := db.Table("translation_drafts").WhereEq("actor", models.CurrentUser(r).ID).WhereEq("area", f.Area).WhereEq("locale", f.Locale).Get[draft](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(rows) > 0 {
		props["draftVersion"] = rows[0].Version
		props["draftBase"] = rows[0].Revision
		if f.Version == 0 {
			props["changes"] = rows[0].Phrases.V
		}
	}
	props["languageNames"] = languages.Names(true, false)
	if adminaccess.Current(r).Owner() {
		props["definitions"] = languages.Definitions()
		props["registryVersion"] = languages.LocaleRevision
	}
	if adminaccess.Current(r).Has(adminaccess.ProductsRead) && f.Locale != "it" {
		missing := db.Table("catalog_products AS p").WhereRaw("NOT EXISTS (SELECT 1 FROM catalog_products_translations t WHERE t.entity_id=p.id AND t.locale=? AND t.name<>'' AND (p.description='' OR t.description<>''))", f.Locale)
		count, err := missing.Count(r)
		if err != nil {
			return web.Fail(err)
		}
		type product struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		}
		rows, err := missing.Select("p.id", "p.name").OrderBy("p.id").Offset((f.Page - 1) * 20).Limit(20).Get[product](r)
		if err != nil {
			return web.Fail(err)
		}
		props["missingPage"] = f.Page
		props["missingProducts"] = rows
		props["missingCount"] = count
	}
	return inertia.Render("Admin/Settings/Translations", props)
}

func Update(r *web.Request) *web.Response {
	input, err := r.Bind[change]()
	if err != nil {
		return web.Fail(err)
	}
	languages, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if !languages.Available(input.Locale) || !slices.Contains(areas(r), input.Area) {
		return web.Abort(403)
	}
	if input.Revision == nil || *input.Revision < 0 || len(input.Data) > 1<<20 {
		return web.Invalid("payload", lang.Get(r, "Check the file version and size."))
	}
	var entries []entry
	if json.Unmarshal([]byte(input.Data), &entries) != nil || entries == nil {
		return web.Invalid("payload", lang.Get(r, "Invalid format."))
	}
	values := texts.Lines{}
	for _, e := range entries {
		phrase, ok := texts.Standard()[input.Area][e.Key]
		if !ok || values[e.Key] != "" || !texts.Valid(phrase.English, e.Value) {
			return web.Invalid("payload", fmt.Sprintf(lang.Get(r, "Check the key, parameters and lines of entry %q."), e.Key))
		}
		values[e.Key] = e.Value
	}
	actor := models.CurrentUser(r)
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.LockActor(ctx, actor, adminaccess.SettingsWrite)
		if err != nil {
			return err
		}
		if (input.Area == "emails" || input.Area == "admin") && !role.Owner() {
			return catalog.Invalid("payload", lang.Get(r, "Only the owner can perform this action."))
		}
		if _, err = db.Table("store_identity").WhereEq("id", 1).LockForUpdate().Select("id").First[int64](ctx); err != nil {
			return err
		}
		revisions := db.Table("translation_revisions")
		latest, err := revisions.WhereEq("area", input.Area).WhereEq("locale", input.Locale).SelectRaw("COALESCE(MAX(revision),0)").First[int64](ctx)
		if err != nil {
			return err
		}
		if latest != *input.Revision {
			return catalog.Invalid("payload", lang.Get(r, "Another user updated the translations. Reload the page."))
		}
		return input.apply(ctx, actor.ID, values, latest)
	})
	if err != nil {
		return web.Fail(err)
	}
	message := map[string]string{"draft": lang.Get(r, "Draft saved."), "discard": lang.Get(r, "Draft deleted."), "selected": lang.Get(r, "Selection published.")}[input.Action]
	if message == "" {
		message = lang.Get(r, "Translations published.")
	}
	inertia.Flash(r, "toast", message)
	return web.Redirect("/admin/settings/translations?" + url.Values{"locale": {input.Locale}, "area": {input.Area}}.Encode())
}
