package promotions

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/storecontent"
	"app/support/storefront"
)

func Index(r *web.Request) *web.Response {
	banners, err := storecontent.PublicPromotions(r, storefront.Locale(r), catalog.PublicProducts)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Promotions/Index", inertia.Props{"promotions": banners})
}
