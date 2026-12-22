package discovery

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/db"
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
	if origin := mapOrigin(r); origin != "" && !storefront.Current(r).MaintenanceEnabled {
		body += "Sitemap: " + origin + "/sitemap.xml\n"
	}
	return web.Text(body).WithHeader("Cache-Control", "no-cache")
}

type location struct {
	URL    string    `xml:"loc"`
	Images []picture `xml:"image:image"`
}

type picture struct {
	URL string `xml:"image:loc"`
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
		Select("localized_text", "slug", "name_en", "body_en", "seo_title_en", "seo_description_en").Get[storecontent.Page](r)
	if err != nil {
		return web.Fail(err)
	}
	languages := shoplocale.For(r)
	enabled := enabledLocales(languages)
	var urls []location
	for _, path := range []string{"/", "/products", "/brands"} {
		for _, locale := range enabled {
			urls = append(urls, location{URL: origin + languages.Path(locale, path)})
		}
	}
	for _, group := range []struct {
		path  string
		query *db.Query
	}{{"/brands/", catalog.ActiveBrands}, {"/catalog/", catalog.ActiveCategories}} {
		slugs, err := group.query.Select("slug").OrderBy("id").Limit(maxEntries).Get[string](r)
		if err != nil {
			return web.Fail(err)
		}
		rules, e := storefront.IndexEditions(r, strings.Trim(group.path, "/"), slugs)
		if e != nil {
			return web.Fail(e)
		}
		for _, slug := range slugs {
			for _, locale := range enabled {
				if rules[slug][locale].Excluded {
					continue
				}
				urls = append(urls, location{URL: origin + languages.Path(locale, group.path+url.PathEscape(slug))})
			}
		}
	}
	for _, page := range pages {
		path := "/pages/" + url.PathEscape(page.Slug)
		for _, locale := range enabled {
			if locale == "it" || locale == languages.Primary || locale == "en" && page.HasEnglish() || page.Localized.V[locale].Body != "" {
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
	products, err := catalog.PublicProducts.OrderBy("id").Offset((page-1)*productsPerMap).Limit(productsPerMap).Select("id", "slug").SelectRaw(storefront.ImageColumn).Get[struct {
		ID          int64
		Slug, Image string
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(products) == 0 {
		return unavailable()
	}
	languages := shoplocale.For(r)
	enabled := enabledLocales(languages)
	urls := make([]location, 0, len(products)*len(enabled))
	var slugs []string
	ids := make([]int64, 0, len(products))
	for _, p := range products {
		slugs = append(slugs, p.Slug)
		ids = append(ids, p.ID)
	}
	rules, e := storefront.IndexEditions(r, "products", slugs)
	if e != nil {
		return web.Fail(e)
	}
	photos, err := db.Table("catalog_product_images").WhereIn("product_id", ids).Select("product_id").SelectRaw(storefront.ImageColumn).OrderBy("position").Get[struct {
		ProductID int64 `db:"product_id"`
		Image     string
	}](r)
	if err != nil {
		return web.Fail(err)
	}
	gallery := map[int64][]string{}
	for _, p := range photos {
		gallery[p.ProductID] = append(gallery[p.ProductID], p.Image)
	}
	for _, p := range products {
		var images []picture
		seen := map[string]bool{}
		for _, src := range append([]string{p.Image}, gallery[p.ID]...) {
			if strings.HasPrefix(src, "/") && catalog.ValidImage(src) {
				src = origin + src
			}
			u, e := url.Parse(src)
			if e == nil && u.Host != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https") && !seen[src] && len(images) < 1000 {
				images = append(images, picture{src})
				seen[src] = true
			}
		}
		path := "/products/" + url.PathEscape(p.Slug)
		for _, locale := range enabled {
			if rules[p.Slug][locale].Excluded {
				continue
			}
			urls = append(urls, location{URL: origin + languages.Path(locale, rules[p.Slug].Path(locale, path)), Images: images})
		}
	}
	return urlSet(urls)
}

func enabledLocales(languages shoplocale.Languages) []string {
	codes := []string{languages.Primary}
	for _, code := range languages.Ordered() {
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
		ImageNS string     `xml:"xmlns:image,attr"`
		List    []location `xml:"url"`
	}{XMLNS: namespace, ImageNS: "http://www.google.com/schemas/sitemap-image/1.1", List: urls})
}

func xmlResponse(value any) *web.Response {
	body, err := xml.Marshal(value)
	if err != nil {
		return web.Fail(err)
	}
	return web.Text(xml.Header+string(body)).WithHeader("Content-Type", "application/xml; charset=utf-8").
		WithHeader("Cache-Control", "no-cache")
}
