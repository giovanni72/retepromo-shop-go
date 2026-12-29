package informationpages

import (
	"net/http"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storecontent"
	"app/support/storefront"
)

func Show(r *web.Request) *web.Response {
	slug := r.PathValue("slug")
	if !catalog.ValidSlug(slug) {
		return web.Abort(404)
	}
	page, err := storecontent.PublishedPages().SelectRaw("store_pages.*").
		WhereIn("id", storecontent.Slugs.WhereEq("slug", slug).Select("page_id")).First[storecontent.PublicPage](r)
	if err != nil {
		return web.Fail(err)
	}
	languages, language := shoplocale.For(r), storefront.Locale(r)
	if slug != page.Slug {
		return web.Redirect(languages.Path(language, "/pages/"+page.Slug)).WithStatus(http.StatusMovedPermanently)
	}
	editions := storefront.Editions{}
	available := []string{}
	for _, code := range languages.Ordered() {
		if page.Available(code, languages.Primary) {
			available = append(available, code)
		} else {
			editions[code] = storefront.Edition{Excluded: true}
		}
	}
	display := language
	if editions[language].Excluded && page.Essential() {
		if len(available) == 0 {
			return web.Abort(404)
		}
		display = languages.Primary
		if editions[display].Excluded {
			display = available[0]
		}
	}
	content, _, err := page.Render(r, display, languages.Primary)
	if err != nil {
		return web.Fail(err)
	}
	name, body, rich, seoTitle, seoDescription := content.Name, content.Body, content.Rich, content.SEOTitle, content.SEODescription
	hasEnglish := page.HasEnglish()
	if seoTitle == "" {
		seoTitle = name
	}
	head.Merge(r, storefront.PageHead(r, "/pages/"+slug, storefront.Metadata{Title: seoTitle, Description: seoDescription}, 1, editions))
	response := inertia.Render("Shop/Content/Page", inertia.Props{"slug": page.Slug, "name": name, "body": body, "rich": rich,
		"seoTitle": seoTitle, "seoDescription": seoDescription, "language": display, "pageEditions": available, "fallback": display != language, "hasEnglish": hasEnglish, "publicOrigin": storefront.Origin(r)})
	if editions[language].Excluded {
		response.WithHeader("X-Robots-Tag", storefront.NoIndex)
	}
	return response
}
