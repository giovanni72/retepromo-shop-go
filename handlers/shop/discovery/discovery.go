package discovery

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"

	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storecontent"
	"app/support/storefront"
)

const (
	namespace      = "http://www.sitemaps.org/schemas/sitemap/0.9"
	maxEntries     = 50000
	productsPerMap = 1000
)

func Robots(r *web.Request) *web.Response {
	body := "User-agent: *\nDisallow:\n"
	if origin := mapOrigin(r); origin != "" {
		body += "Sitemap: " + origin + "/sitemap.xml\n"
	}
	return web.Text(body).WithHeader("Cache-Control", "no-cache")
}

type location struct {
	URL string `xml:"loc"`
}

func Index(r *web.Request) *web.Response {
	origin := mapOrigin(r)
	if origin == "" {
		return unavailable()
	}
	count, err := catalog.PublicProducts.Count(r)
	if err != nil {
		return web.Fail(err)
	}
	shards := (count + productsPerMap - 1) / productsPerMap
	if shards >= maxEntries {
		return web.Abort(http.StatusServiceUnavailable)
	}
	maps := []location{{URL: origin + "/sitemap-catalog.xml"}}
	for page := 1; page <= shards; page++ {
		maps = append(maps, location{URL: fmt.Sprintf("%s/sitemap-products.xml?page=%d", origin, page)})
	}
	return xmlResponse(struct {
		XMLName xml.Name   `xml:"sitemapindex"`
		XMLNS   string     `xml:"xmlns,attr"`
		List    []location `xml:"sitemap"`
	}{XMLNS: namespace, List: maps})
}

func Catalog(r *web.Request) *web.Response {
	origin := mapOrigin(r)
	if origin == "" {
		return unavailable()
	}
	pages, err := storecontent.Pages.WhereEq("published", true).OrderBy("id").Limit(maxEntries-1).
		Select("slug", "name_en", "body_en", "seo_title_en", "seo_description_en").Get[storecontent.Page](r)
	if err != nil {
		return web.Fail(err)
	}
	languages := shoplocale.For(r)
	enabled := enabledLocales(languages)
	var urls []location
	for _, path := range []string{"/", "/products"} {
		for _, locale := range enabled {
			urls = append(urls, location{URL: origin + languages.Path(locale, path)})
		}
	}
	for _, page := range pages {
		path := "/pages/" + url.PathEscape(page.Slug)
		for _, locale := range enabled {
			if locale != "en" || languages.Primary == "en" || page.HasEnglish() {
				urls = append(urls, location{URL: origin + languages.Path(locale, path)})
			}
		}
	}
	if len(urls) > maxEntries {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return urlSet(urls)
}

func Products(r *web.Request) *web.Response {
	origin := mapOrigin(r)
	if origin == "" {
		return unavailable()
	}
	query, err := r.Query[struct {
		Page *int `json:"page"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	page := 1
	if query.Page != nil {
		page = *query.Page
	}
	if page < 1 || page >= maxEntries {
		return unavailable()
	}
	slugs, err := catalog.PublicProducts.OrderBy("id").Offset((page - 1) * productsPerMap).Limit(productsPerMap).Select("slug").Get[string](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(slugs) == 0 {
		return unavailable()
	}
	languages := shoplocale.For(r)
	enabled := enabledLocales(languages)
	urls := make([]location, 0, len(slugs)*len(enabled))
	for _, slug := range slugs {
		path := "/products/" + url.PathEscape(slug)
		for _, locale := range enabled {
			urls = append(urls, location{URL: origin + languages.Path(locale, path)})
		}
	}
	return urlSet(urls)
}

func enabledLocales(languages shoplocale.Languages) []string {
	codes := []string{languages.Primary}
	for _, code := range []string{"it", "en"} {
		if code != languages.Primary && languages.Enabled(code) {
			codes = append(codes, code)
		}
	}
	return codes
}

func mapOrigin(r *web.Request) string {
	if !storefront.Current(r).IndexingEnabled {
		return ""
	}
	return storefront.Origin(r)
}

func unavailable() *web.Response {
	return web.Text("Mappa del sito non disponibile.").WithStatus(http.StatusNotFound).WithHeader("Cache-Control", "no-cache")
}

func urlSet(urls []location) *web.Response {
	return xmlResponse(struct {
		XMLName xml.Name   `xml:"urlset"`
		XMLNS   string     `xml:"xmlns,attr"`
		List    []location `xml:"url"`
	}{XMLNS: namespace, List: urls})
}

func xmlResponse(value any) *web.Response {
	body, err := xml.Marshal(value)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(xml.Header+string(body)).WithHeader("Content-Type", "application/xml; charset=utf-8").
		WithHeader("Cache-Control", "no-cache")
}
