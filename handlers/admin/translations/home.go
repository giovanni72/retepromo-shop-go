package translations

import (
	"context"
	"fmt"
	"net/url"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/homepage"
	"app/support/operationlog"
	"app/support/shoplocale"
)

type Home struct{}

type homeSelection struct {
	Locale  string `json:"locale"`
	Version int64  `json:"version"`
}

type homeRow struct {
	Section int           `json:"section"`
	Tile    int           `json:"tile"`
	Hidden  bool          `json:"hidden"`
	FAQ     bool          `json:"faq"`
	Image   bool          `json:"image"`
	Source  homepage.Copy `json:"source"`
	Text    homepage.Copy `json:"text"`
}

func homeVersions(ctx context.Context) ([]homepage.Version, error) {
	return db.Table("store_home_versions").Select("revision", "mode", "name", "starts_at", "ends_at").WhereRaw(`
 (mode='published' AND revision=(SELECT max(revision) FROM store_home_versions WHERE mode IN ('published','standard')))
 OR (mode='scheduled' AND NOT superseded AND ends_at>?)`, date.Now(ctx).Unix()).OrderBy("starts_at").Get[homepage.Version](ctx)
}

func homeRows(layout homepage.Layout, locale, primary string) []homeRow {
	rows := []homeRow{}
	for i, s := range layout {
		if s.Kind == "divider" {
			continue
		}
		add := func(j int, copy homepage.Translation, image bool) {
			rows = append(rows, homeRow{Section: i, Tile: j, Hidden: s.Hidden, FAQ: j >= 0 && s.Kind == "faq", Image: image, Source: copy.For(primary, s.Fallback), Text: copy[locale]})
		}
		add(-1, s.Copy, false)
		for j, tile := range s.Tiles {
			add(j, tile.Copy, tile.Image > 0)
		}
	}
	return rows
}

func (Home) Index(r *web.Request) *web.Response {
	in, err := r.Query[homeSelection]()
	if err != nil {
		return web.Fail(err)
	}
	languages, err := shoplocale.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if !languages.Available(in.Locale) {
		return web.Abort(404)
	}
	state, err := homepage.History(r, 0)
	if err != nil {
		return web.Fail(err)
	}
	list, err := homeVersions(db.Writer(r))
	if err != nil {
		return web.Fail(err)
	}
	if in.Version == 0 && len(list) > 0 {
		in.Version = list[0].Revision
	}
	rows := []homeRow{}
	for _, v := range list {
		if v.Revision != in.Version {
			continue
		}
		doc, err := homepage.Get(r, v.Revision)
		if err != nil {
			return web.Fail(err)
		}
		rows = homeRows(doc.Sections, in.Locale, languages.Primary)
	}
	if in.Version != 0 && len(rows) == 0 {
		return web.Abort(404)
	}
	return inertia.Render("Admin/Settings/HomeTranslations", inertia.Props{
		"locale": in.Locale, "version": in.Version, "versions": list, "revision": state.Revision, "rows": rows,
		"primary": languages.Primary, "languageNames": languages.Names(true, false),
	}).WithHeader("Cache-Control", "private, no-store")
}

func (Home) Update(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Locale   string          `json:"locale"`
		Version  int64           `json:"version"`
		Revision *int64          `json:"revision"`
		Texts    []homepage.Copy `json:"texts"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	var saved int64
	err = operationlog.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.SettingsWrite)
		if err != nil {
			return err
		}
		if !role.Has(adminaccess.PagesWrite) || !role.Has(adminaccess.PagesRead) {
			return catalog.Invalid("texts", lang.Get(ctx, "Insufficient permissions."))
		}
		languages, err := shoplocale.Load(ctx)
		if err != nil {
			return err
		}
		if !languages.Available(in.Locale) {
			return catalog.Invalid("texts", lang.Get(ctx, "Language unavailable."))
		}
		list, err := homeVersions(ctx)
		if err != nil {
			return err
		}
		for _, v := range list {
			if v.Revision != in.Version {
				continue
			}
			doc, err := homepage.Get(ctx, in.Version)
			if err != nil {
				return err
			}
			rows := homeRows(doc.Sections, in.Locale, languages.Primary)
			if len(in.Texts) != len(rows) {
				break
			}
			for i, row := range rows {
				target := &doc.Sections[row.Section].Copy
				if row.Tile >= 0 {
					target = &doc.Sections[row.Section].Tiles[row.Tile].Copy
				}
				if *target == nil {
					*target = homepage.Translation{}
				}
				value := in.Texts[i]
				if row.FAQ {
					value.Button, value.Href = "", ""
				}
				if !row.Image {
					value.Alt = ""
				}
				if value == (homepage.Copy{}) {
					delete(*target, in.Locale)
				} else {
					(*target)[in.Locale] = value
				}
				c := target.For(in.Locale, languages.Primary, doc.Sections[row.Section].Fallback)
				if c.Button != "" && c.Href == "" && !doc.Sections[row.Section].Hidden {
					return catalog.Invalid("texts", fmt.Sprintf(lang.Get(ctx, "Section %d · %s"), row.Section+1, lang.Get(ctx, "Invalid link.")))
				}
			}
			input := homepage.Input{Revision: in.Revision, Name: doc.Name, Mode: v.Mode, Sections: doc.Sections, StartsAt: v.StartsAt, EndsAt: v.EndsAt}
			if v.Mode == "scheduled" {
				input.Replace = v.Revision
			}
			result, err := homepage.Save(ctx, input, false)
			saved = result.Revision
			return err
		}
		return catalog.Invalid("texts", lang.Get(ctx, "The entry has changed. Reload the page."))
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Changes saved."))
	return web.Redirect(fmt.Sprintf("/admin/settings/translations/home?locale=%s&version=%d", url.QueryEscape(in.Locale), saved))
}
