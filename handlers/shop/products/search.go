package products

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/shops"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storefront"
)

type searchInput struct {
	ListingInput
	Header   bool                    `json:"header"`
	Inferred bool                    `json:"inferred"`
	Page     *int                    `json:"page"`
	Scope    storefront.CatalogScope `json:"scope"`
}

func StartSearch(r *web.Request) *web.Response {
	input, err := r.Query[searchInput]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.normalize() || !input.validPage() {
		return web.Abort(400)
	}
	size, valid := input.resolvePageSize(r)
	if !valid {
		return web.Abort(400)
	}
	if input.Header && input.Search != "" {
		input.Product = (services.From(r).AISearch || shops.CurrentCatalogOperator(r) != nil) && catalog.IsProductTerm(input.Search)
		input.CatalogFilters, err = storefront.ResolveHeaderSearch(r, input.CatalogFilters, input.Inferred && input.Category != "")
		if err != nil {
			return web.Fail(err)
		}
	}
	path, scope := "/products", storefront.AllProducts
	var taxonomy *db.Query
	switch {
	case input.Search != "":
		path, scope = searchPath(input.Search), storefront.Search
	case input.Brand != "" && (input.Scope == storefront.Brand || input.Category == ""):
		path, scope = "/brands/"+input.Brand, storefront.Brand
		taxonomy = catalog.ActiveBrands.WhereEq("slug", input.Brand)
	case input.Category != "":
		path, scope = "/catalog/"+input.Category, storefront.Category
		taxonomy = catalog.ActiveCategories.WhereEq("slug", input.Category)
	}
	if taxonomy != nil {
		exists, err := taxonomy.Exists(r)
		if err != nil {
			return web.Fail(err)
		}
		if !exists {
			return web.Abort(404)
		}
	}
	target := shoplocale.For(r).Path(storefront.Locale(r), path)
	params := input.Query(scope)
	if input.PageSize != "" || size != catalogPageSizes[0] {
		params.Set("per_page", strconv.Itoa(size))
	}
	if len(params) != 0 {
		target += "?" + params.Encode()
	}
	page := web.Redirect(target).WithStatus(http.StatusSeeOther).WithHeader("Cache-Control", "private, no-store")
	return input.rememberPageSize(r, page, size)
}

func SearchResults(r *web.Request) *web.Response {
	input, err := r.Query[searchInput]()
	if err != nil {
		return web.Fail(err)
	}
	input.Search = r.PathValue("term")
	if !input.normalize() || !input.validPage() || input.Search == "" {
		return web.Abort(400)
	}
	return renderListing(r, input.ListingInput, searchPath(input.Search), storefront.Search)
}

func (input searchInput) validPage() bool {
	return input.Page == nil || (*input.Page >= 1 && *input.Page <= 1_000_000)
}

func searchPath(term string) string {
	segment := strings.ReplaceAll(url.QueryEscape(term), "+", "%20")
	// Browsers remove path segments consisting solely of one or two dots.
	if segment == "." || segment == ".." {
		segment += "%20"
	}
	return "/search/" + segment
}

type SearchSuggestions struct{}

func (SearchSuggestions) Index(r *web.Request) *web.Response {
	input, err := r.Query[struct {
		ListingInput
		Probe bool `json:"probe"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.normalize() || input.Search == "" {
		return web.Abort(400)
	}
	if input.Probe {
		direct, err := storefront.DirectSearch(r, input.Search)
		if err != nil {
			return web.Fail(err)
		}
		return web.JSON(map[string]bool{"direct": direct})
	}
	if utf8.RuneCountInString(input.Search) < 3 {
		return web.Abort(400)
	}
	cards, err := storefront.Suggestions(r, input.Search)
	if err != nil {
		return web.Fail(err)
	}
	group, err := cart.RequestOwner(r).QuantitySchedule(r)
	if err != nil {
		return web.Fail(err)
	}
	if err = storefront.PrepareCards(r, cards, "", group.Tiers); err != nil {
		return web.Fail(err)
	}
	items := make([]map[string]any, 0, len(cards))
	for _, card := range cards {
		items = append(items, map[string]any{
			"name": card.Name, "model": card.Model, "slug": card.Slug, "image": card.Image, "photo": card.Photo,
			"configured": card.Configured, "net_cents": card.NetCents, "price_cents": card.PriceCents, "tiers": card.Tiers,
		})
	}
	return web.JSON(items)
}
