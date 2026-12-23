package storefront

import (
	texts "app/resources/translations"
	"cmp"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/head"

	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/shoplocale"
)

type Metadata struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

func SEO(r *web.Request, kind, slug, name, brand string, manual Metadata) (Metadata, error) {
	table := map[string]string{"products": "catalog_products", "brands": "catalog_brands", "catalog": "catalog_categories"}[kind]
	if table == "" || manual.Title != "" && manual.Description != "" {
		return manual, nil
	}
	identity, err := Identity(r)
	if err != nil {
		return manual, err
	}
	templates, err := db.Select[Metadata](r, `SELECT title,description FROM store_seo WHERE kind=? AND locale=? AND (target=0 OR target=(SELECT id FROM `+table+` WHERE slug=?)) ORDER BY target DESC`, kind, Locale(r), slug)
	if err != nil {
		return manual, err
	}
	tokens := strings.NewReplacer("{negozio}", cmp.Or(identity.Name, config.From(r).App.Name), "{nome}", name, "{marchio}", brand, "{prodotto}", name, "{categoria}", name)
	for _, t := range templates {
		if manual.Title == "" {
			manual.Title = strings.TrimSpace(tokens.Replace(t.Title))
		}
		if manual.Description == "" {
			manual.Description = strings.TrimSpace(tokens.Replace(t.Description))
		}
	}
	return manual, nil
}

func MissingSlug(r *web.Request, kind string, err error) *web.Response {
	var missing *db.NotFoundError
	if err != nil && !errors.As(err, &missing) {
		return web.Fail(err)
	}
	scope := map[string]*db.Query{"products": catalog.PublicProducts, "brands": catalog.ActiveBrands, "catalog": catalog.ActiveCategories}[kind]
	if scope == nil {
		return web.Abort(404)
	}
	history := db.Table("store_slug_history").WhereEq("kind", kind).WhereEq("slug", r.PathValue("slug")).Select("target")
	slug, e := scope.WhereIn("id", history).Select("slug").First[string](r)
	if e != nil {
		return web.Fail(e)
	}
	if !catalog.ValidSlug(slug) || slug == r.PathValue("slug") {
		return web.Abort(404)
	}
	return web.Redirect(shoplocale.For(r).Path(Locale(r), "/"+kind+"/"+slug)).WithStatus(http.StatusMovedPermanently).WithHeader("Cache-Control", "no-store")
}

func PageHead(r *web.Request, local string, meta Metadata, page int, editions Editions) head.Head {
	origin := Origin(r)
	languages := shoplocale.For(r)
	locale := Locale(r)
	if editions[locale].Excluded {
		locale = languages.Primary
	}
	if page > 1 {
		local += "?page=" + strconv.Itoa(page)
		meta.Title += texts.Get(r, " · Page ") + strconv.Itoa(page)
	}
	h := head.Head{Title: meta.Title, TitleTemplate: "%s", Description: meta.Description, Type: "website", TwitterCard: "summary"}
	if origin == "" {
		return h
	}
	absolute := func(code string) string { return origin + languages.Path(code, editions.Path(code, local)) }
	h.Canonical = head.CanonicalURL(absolute(locale))
	h.Meta = map[string]string{"og:url": absolute(locale)}
	if code := openGraphLocale(Locale(r)); code != "" {
		h.Meta["og:locale"] = code
	}
	for _, code := range languages.Ordered() {
		if languages.Enabled(code) && !editions[code].Excluded {
			h.Links = append(h.Links, head.Link{Rel: "alternate", Hreflang: code, Href: absolute(code)})
		}
	}
	h.Links = append(h.Links, head.Link{Rel: "alternate", Hreflang: "x-default", Href: absolute(languages.Primary)})
	return h
}

func openGraphLocale(code string) string {
	if language, region, ok := strings.Cut(code, "-"); ok && shoplocale.Dynamic(code) {
		return language + "_" + strings.ToUpper(region)
	}
	return map[string]string{"it": "it_IT", "en": "en_GB", "fr": "fr_FR", "de": "de_DE", "es": "es_ES"}[code]
}
