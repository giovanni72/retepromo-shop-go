package products

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/cookie"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/cart"
	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storefront"
)

const (
	catalogPageSizeCookie = "retepromo_catalog_page_size"
	catalogViewCookie     = "retepromo_catalog_view"
)

var catalogPageSizes = []int{21, 42, 63, 84, 96}

// ListingInput is exported so the request binder can fill it inside searchInput.
type ListingInput struct {
	storefront.CatalogFilters
	PageSize string `json:"per_page"`
}

func Index(r *web.Request) *web.Response {
	return listing(r, storefront.AllProducts)
}

func Category(r *web.Request) *web.Response {
	return listing(r, storefront.Category)
}

func Brand(r *web.Request) *web.Response {
	return listing(r, storefront.Brand)
}

func RedirectCatalog(r *web.Request) *web.Response {
	target := shoplocale.For(r).Path(storefront.Locale(r), "/products")
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	return web.Redirect(target).WithStatus(301)
}

func listing(r *web.Request, fixed storefront.CatalogScope) *web.Response {
	input, err := r.Query[ListingInput]()
	if err != nil {
		return web.Fail(err)
	}
	basePath := "/products"
	if fixed != storefront.AllProducts {
		slug := r.PathValue("slug")
		if !catalog.ValidSlug(slug) {
			return web.Abort(404)
		}
		switch fixed {
		case storefront.Category:
			basePath, input.Category = "/catalog/"+slug, slug
		case storefront.Brand:
			basePath, input.Brand = "/brands/"+slug, slug
		}
	}
	if !input.normalize() {
		return web.Abort(400)
	}
	return renderListing(r, input, basePath, fixed)
}

func renderListing(r *web.Request, input ListingInput, basePath string, fixed storefront.CatalogScope) *web.Response {
	size, valid := input.resolvePageSize(r)
	if !valid {
		return web.Abort(400)
	}
	requestedView := input.View
	if requestedView == "" {
		input.View = r.CookieValue(catalogViewCookie)
	}
	if input.View != storefront.ListView {
		input.View = "grid"
	}
	pagination := r.Page(size)
	if fixed == storefront.Search {
		pagination.URL, _ = url.Parse(shoplocale.For(r).Path(storefront.Locale(r), basePath))
	}
	group, err := cart.RequestOwner(r).QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	listing, err := storefront.ListProducts(r, input.CatalogFilters, pagination, fixed, group.Tiers)
	if err != nil {
		return web.Fail(err)
	}
	if listing.Page == nil {
		return web.Abort(404)
	}
	page := inertia.Render("Shop/Products/Index", inertia.Props{
		"products": listing.Page, "filters": input.CatalogFilters, "categories": listing.Categories,
		"brands": listing.Brands, "colors": listing.Colors, "selectedBrand": listing.SelectedBrand, "selectedCategory": listing.SelectedCategory,
		"pageSizes": catalogPageSizes, "basePath": basePath, "scope": fixed, "publicOrigin": storefront.Origin(r),
	}).WithHeader("Cache-Control", "private, no-store")
	page = input.rememberPageSize(r, page, size)
	if requestedView != "" && requestedView != r.CookieValue(catalogViewCookie) {
		preference := cookie.New(catalogViewCookie, input.View, 180*24*time.Hour)
		preference.Path = "/"
		page = page.WithCookie(preference)
	}
	return page
}

func (input *ListingInput) normalize() bool {
	if !utf8.ValidString(input.Search) || utf8.RuneCountInString(input.Search) > 120 || strings.ContainsFunc(input.Search, unicode.IsControl) ||
		(input.Category != "" && !catalog.ValidSlug(input.Category)) || (input.Brand != "" && !catalog.ValidSlug(input.Brand)) ||
		(input.View != "" && input.View != "grid" && input.View != storefront.ListView) ||
		(input.Color != "" && !slices.Contains(storefront.ColorFamilies, input.Color)) {
		return false
	}
	input.Search = strings.TrimSpace(input.Search)
	return true
}

func (input ListingInput) resolvePageSize(r *web.Request) (int, bool) {
	if input.PageSize != "" {
		requested, err := strconv.Atoi(input.PageSize)
		return requested, err == nil && slices.Contains(catalogPageSizes, requested)
	}
	size, _ := strconv.Atoi(r.CookieValue(catalogPageSizeCookie))
	if !slices.Contains(catalogPageSizes, size) {
		size = catalogPageSizes[0]
	}
	return size, true
}

func (input ListingInput) rememberPageSize(r *web.Request, page *web.Response, size int) *web.Response {
	if input.PageSize != "" && strconv.Itoa(size) != r.CookieValue(catalogPageSizeCookie) {
		preference := cookie.New(catalogPageSizeCookie, strconv.Itoa(size), 180*24*time.Hour)
		preference.Path = "/"
		return page.WithCookie(preference)
	}
	return page
}
