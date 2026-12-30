package home

import (
	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/cart"
	"app/support/catalog"
	"app/support/homepage"
	"app/support/storecontent"
	"app/support/storefront"
)

func Show(r *web.Request) *web.Response {
	identity, err := storefront.Identity(r)
	if err != nil {
		return web.Fail(err)
	}
	locale := storefront.Locale(r)
	layout, err := homepage.Current(r)
	if err != nil {
		return web.Fail(err)
	}
	var sections []storefront.HomeBlock
	if len(layout) > 0 {
		sections, err = storefront.HomeBlocks(r, layout, cart.RequestOwner(r), false)
		if err != nil {
			return web.Fail(err)
		}
	}
	banners := []storecontent.Slide{}
	if len(layout) == 0 && identity.ShowHero {
		banners, err = storecontent.PublicBanners(r, locale, catalog.PublicProducts)
		if err != nil {
			return web.Fail(err)
		}
	}
	featured := []storefront.Card{}
	if len(layout) == 0 && identity.ShowFeatured {
		group, err := cart.RequestOwner(r).QuantitySchedule(r)
		if err != nil {
			return web.Fail(err)
		}
		featured, err = storefront.Featured(r, locale, group.Tiers)
		if err != nil {
			return web.Fail(err)
		}
	}
	name := identity.Name
	if name == "" {
		name = config.From(r).App.Name
	}
	home := identity.Copy(name, locale, identity.Primary)
	head.Merge(r, storefront.PageHead(r, "/", storefront.Metadata{Title: home.SEOTitle, Description: home.SEODescription}, 1, nil))
	return inertia.Render("Home", inertia.Props{"sections": sections, "customHome": len(layout) > 0, "banners": banners, "featured": featured, "showFeatured": len(layout) == 0 && identity.ShowFeatured,
		"home": home, "publicOrigin": storefront.Origin(r)}).WithHeader("Cache-Control", "private, no-store")
}
