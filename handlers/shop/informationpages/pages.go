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
	page, err := storecontent.Pages.WhereEq("published", true).
		WhereIn("id", storecontent.Slugs.WhereEq("slug", slug).Select("page_id")).First[storecontent.Page](r)
	if err != nil {
		return web.Fail(err)
	}
	languages, language := shoplocale.For(r), storefront.Locale(r)
	english := language == "en"
	if slug != page.Slug {
		return web.Redirect(languages.Path(language, "/pages/"+page.Slug)).WithStatus(http.StatusMovedPermanently)
	}
	content, _, err := page.Render(r, language, languages.Primary)
	if err != nil {
		return web.Fail(err)
	}
	name, body, rich, seoTitle, seoDescription := content.Name, content.Body, content.Rich, content.SEOTitle, content.SEODescription
	hasEnglish := page.HasEnglish()
	localized := page.Localized.V[language]
	if seoTitle == "" {
		seoTitle = name
	}
	editions := storefront.Editions{}
	for _, code := range languages.Ordered() {
		if code != languages.Primary && code != "it" && (code == "en" && !hasEnglish || code != "en" && page.Localized.V[code].Body == "") {
			editions[code] = storefront.Edition{Excluded: true}
		}
	}
	head.Merge(r, storefront.PageHead(r, "/pages/"+slug, storefront.Metadata{Title: seoTitle, Description: seoDescription}, 1, editions))
	response := inertia.Render("Shop/Content/Page", inertia.Props{"slug": page.Slug, "name": name, "body": body, "rich": rich,
		"seoTitle": seoTitle, "seoDescription": seoDescription, "language": language, "hasEnglish": hasEnglish, "publicOrigin": storefront.Origin(r)})
	if language != languages.Primary && (english && !hasEnglish || language != "it" && !english && localized.Body == "") {
		response.WithHeader("X-Robots-Tag", storefront.NoIndex)
	}
	return response
}
