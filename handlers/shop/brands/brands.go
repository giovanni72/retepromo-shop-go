package brands

import (
	texts "app/resources/translations"
	"go.laravel.com/head"
	"go.laravel.com/inertia"

	"go.laravel.com/web"

	"app/support/catalog"

	"app/support/storefront"
)

func Index(r *web.Request) *web.Response {
	page, err := catalog.ListPublicBrands(r, r.Page(catalog.PublicBrandPageSize), storefront.Locale(r))
	if err != nil {
		return web.Fail(err)
	}
	head.Merge(r, storefront.PageHead(r, "/brands", storefront.Metadata{Title: texts.Get(r, "Brands")}, page.CurrentPage(), true))
	return storefront.Paginated(r, inertia.Render("Shop/Brands/Index", inertia.Props{
		"brands": page, "publicOrigin": storefront.Origin(r),
	}).WithHeader("Cache-Control", "private, no-store"), page.CurrentPage())
}
