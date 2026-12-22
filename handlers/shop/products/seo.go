package products

import (
	texts "app/resources/translations"
	"cmp"
	"fmt"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"

	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storefront"
)

func productHead(r *web.Request, editions storefront.Editions, p product, brand string, variants []variant, photos []string, currency, display string, public bool) {
	local := "/products/" + p.Slug
	h := storefront.PageHead(r, local, storefront.Metadata{Title: cmp.Or(p.SEOTitle, p.Name), Description: p.SEODescription}, 1, editions)
	local = editions.Path(storefront.Locale(r), local)
	h.Type = "product"
	origin := storefront.Origin(r)
	if origin == "" {
		head.Merge(r, h)
		return
	}
	absolute := func(path string) string { return origin + shoplocale.For(r).Path(storefront.Locale(r), path) }
	schema := jsonld.Product{Name: p.Name, Description: p.SEODescription, SKU: p.Model}
	if brand != "" {
		schema.Brand = &jsonld.Brand{Name: brand}
	}
	image := p.Image
	if image == "" && len(photos) > 0 {
		image = photos[0]
	}
	if image != "" && catalog.ValidImage(image) {
		if strings.HasPrefix(image, "/") {
			image = origin + image
		}
		schema.Image = image
		h.Images = []head.Image{{URL: image, Alt: p.Name}}
		h.TwitterCard = "summary_large_image"
	}
	totals := p.Totals
	if len(variants) > 0 && p.Available {
		found := false
		for _, v := range variants {
			if v.Available && (!found || v.Totals.Gross < totals.Gross) {
				totals = v.Totals
				found = true
			}
		}
	}
	cents := totals.Gross
	if display == "exclusive" {
		cents = totals.Net
	}
	if public && cents > 0 {
		availability := jsonld.OutOfStock
		if p.Available {
			availability = jsonld.InStock
		}
		schema.Offers = &jsonld.Offer{URL: absolute(local), Price: fmt.Sprintf("%d.%02d", cents/100, cents%100), Currency: currency, Availability: availability}
	}
	h.Schemas = []head.Schema{schema, jsonld.Breadcrumbs{{Name: "Home", URL: absolute("/")}, {Name: texts.Get(r, "Products"), URL: absolute("/products")}, {Name: p.Name, URL: absolute(local)}}}
	head.Merge(r, h)
}
