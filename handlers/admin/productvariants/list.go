package productvariants

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/catalog"
	"app/support/fiscal"
)

const pageSizeCookie = "retepromo_admin_variant_page_size"

var pageSizes = []int{10, 20, 25, 50, 100}

type variantFilters struct {
	Search      string `json:"q"`
	SKU         string `json:"sku"`
	Combination string `json:"combination"`
	Status      string `json:"status"`
	PerPage     int    `json:"per_page"`
	Page        int    `json:"page"`
}

func readFilters(r *web.Request) (variantFilters, error) {
	filters, err := r.Query[variantFilters]()
	if err != nil {
		return filters, err
	}
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "q", filters.Search, 120, false, false)
	catalog.CheckText(r, &invalid, "sku", filters.SKU, 120, false, false)
	catalog.CheckText(r, &invalid, "combination", filters.Combination, 120, false, false)
	switch filters.Status {
	case "", "active", "inactive":
	default:
		invalid.Add("status", lang.Get(r, "Choose a valid state."))
	}
	if filters.PerPage != 0 && !slices.Contains(pageSizes, filters.PerPage) {
		invalid.Add("per_page", lang.Get(r, "Choose a number of variants per page available."))
	}
	if len(invalid) > 0 {
		return filters, &web.InputError{Fields: invalid}
	}
	filters.Search = strings.TrimSpace(filters.Search)
	filters.SKU = strings.TrimSpace(filters.SKU)
	filters.Combination = strings.TrimSpace(filters.Combination)
	if filters.PerPage == 0 {
		filters.PerPage, _ = strconv.Atoi(r.CookieValue(pageSizeCookie))
		if !slices.Contains(pageSizes, filters.PerPage) {
			filters.PerPage = 25
		}
	}
	return filters, nil
}

func (f variantFilters) query() url.Values {
	params := url.Values{"per_page": {strconv.Itoa(f.PerPage)}}
	if f.Page > 1 {
		params.Set("page", strconv.Itoa(f.Page))
	}
	for key, value := range map[string]string{"q": f.Search, "sku": f.SKU, "combination": f.Combination, "status": f.Status} {
		if value != "" {
			params.Set(key, value)
		}
	}
	return params
}

func variantListURL(productID int64) string {
	return fmt.Sprintf("/admin/catalog/products/%d/variants", productID)
}

func redirectToVariants(r *web.Request, productID int64) *web.Response {
	if r.URL.RawQuery != "" {
		if filters, err := readFilters(r); err == nil {
			return web.Redirect(variantListURL(productID) + "?" + filters.query().Encode())
		}
	}
	return web.RedirectRoute("catalog.variants", "product", productID)
}

func Index(r *web.Request) *web.Response {
	productID, err := r.PathInt("product")
	if err != nil {
		return web.Fail(err)
	}
	ctx := db.Writer(r)
	product, err := db.Table("catalog_products").Find[models.CatalogProduct](ctx, productID)
	if err != nil {
		return web.Fail(err)
	}
	axes, err := productAxes(ctx, productID)
	if err != nil {
		return web.Fail(err)
	}
	filters, err := readFilters(r)
	if err != nil {
		return web.Abort(400)
	}
	query := filters.apply(variants.WhereEq("product_id", productID))
	page, err := query.OrderBy("sku").OrderBy("id").Paginate[models.CatalogVariant](ctx, r.Page(filters.PerPage))
	if err != nil {
		return web.Fail(err)
	}
	if page.CurrentPage() > page.LastPage() {
		params := filters.query()
		params.Set("page", strconv.Itoa(page.LastPage()))
		return web.Redirect(variantListURL(productID) + "?" + params.Encode())
	}
	settings, err := fiscal.Load(ctx)
	if err != nil {
		return web.Fail(err)
	}
	response := inertia.Render("Admin/Catalog/Variants", inertia.Props{
		"priceMode": settings.PriceMode, "currency": settings.Currency, "product": product, "axes": axes,
		"variants": page.Appends(filters.query()), "filters": filters, "pageSizes": pageSizes, "csrfToken": r.Session().Token(),
	})
	if explicit := r.URL.Query().Get("per_page"); explicit != "" && explicit != r.CookieValue(pageSizeCookie) {
		preference := cookie.New(pageSizeCookie, strconv.Itoa(filters.PerPage), 180*24*time.Hour)
		preference.Path = "/admin/catalog/products"
		response.WithCookie(preference)
	}
	return response
}

func (f variantFilters) apply(query *db.Query) *db.Query {
	const skuMatch = "strpos(lower(sku), lower(?)) > 0"
	const combinationMatch = `EXISTS (
		SELECT 1 FROM jsonb_array_elements_text(catalog_variants.value_ids) WITH ORDINALITY AS choice(id, pos)
		JOIN catalog_option_values v ON v.id = choice.id::bigint
		HAVING strpos(lower(string_agg(v.name, ' / ' ORDER BY choice.pos)), lower(?)) > 0
		    OR strpos(lower(string_agg(coalesce(nullif(v.name_en, ''), v.name), ' / ' ORDER BY choice.pos)), lower(?)) > 0)`
	if f.Search != "" {
		query = query.WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereRaw(skuMatch, f.Search).OrWhereRaw(combinationMatch, f.Search, f.Search)
		})
	}
	if f.SKU != "" {
		query = query.WhereRaw(skuMatch, f.SKU)
	}
	if f.Combination != "" {
		query = query.WhereRaw(combinationMatch, f.Combination, f.Combination)
	}
	if f.Status != "" {
		query = query.WhereEq("active", f.Status == "active")
	}
	return query
}

func productAxes(ctx context.Context, id int64) ([]catalog.Option, error) {
	ids, err := catalog.OptionIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	options, err := catalog.Options(ctx, ids, true)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]catalog.Option, len(options))
	for _, option := range options {
		byID[option.ID] = option
	}
	axes := make([]catalog.Option, len(ids))
	for i, id := range ids {
		axes[i] = byID[id]
	}
	return axes, nil
}
