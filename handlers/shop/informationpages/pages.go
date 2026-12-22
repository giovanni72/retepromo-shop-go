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
	name, body, rich, seoTitle, seoDescription := page.Name, page.Body, page.Rich, page.SEOTitle, page.SEODescription
	bodyLocale := "it"
	hasEnglish := page.HasEnglish()
	if english || languages.Primary == "en" {
		if page.NameEN != "" && (english || name == "") {
			name = page.NameEN
		}
		if page.BodyEN != "" && (english || body == "") {
			body, rich = page.BodyEN, page.RichEN
			bodyLocale = "en"
		}
		if page.SEOTitleEN != "" && (english || seoTitle == "") {
			seoTitle = page.SEOTitleEN
		}
		if page.SEODescriptionEN != "" && (english || seoDescription == "") {
			seoDescription = page.SEODescriptionEN
		}
	}
	localized := page.Localized.V[language]
	if localized.Name != "" {
		name = localized.Name
	}
	if localized.Body != "" {
		body, rich, bodyLocale = localized.Body, localized.Rich, language
	}
	if localized.SEOTitle != "" {
		seoTitle = localized.SEOTitle
	}
	if localized.SEODescription != "" {
		seoDescription = localized.SEODescription
	}
	if rich {
		body, err = storecontent.RenderPageHTML(r, page.ID, bodyLocale, body)
		if err != nil {
			return web.Fail(err)
		}
	}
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
