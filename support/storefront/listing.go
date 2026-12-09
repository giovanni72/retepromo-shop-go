package storefront

import (
	"context"
	"net/url"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/shoplocale"
)

type CatalogFilters struct {
	Search    string `json:"q"`
	Category  string `json:"category"`
	Brand     string `json:"brand"`
	Available bool   `json:"available"`
	Color     string `json:"color"`
	View      string `json:"view"`
}

// ColorFamilies are the hues catalog_color_family can return, in the order the filter shows them.
var ColorFamilies = []string{"white", "black", "grey", "beige", "brown", "red", "pink", "orange", "yellow", "green", "light-blue", "blue", "purple", "multi"}

// colorFilter keeps products with an active variant whose swatch, brand one first, is in a family.
const colorFilter = `EXISTS (SELECT 1 FROM catalog_variants v
	JOIN catalog_product_options po ON po.product_id = v.product_id
	JOIN catalog_options o ON o.id = po.option_id AND o.kind = 'color'
	WHERE v.product_id = catalog_products.id AND v.active
		AND catalog_swatch_family((v.value_ids ->> (po.position - 1))::bigint, catalog_products.brand_id) = ?)`

const ListView = "list"

type CatalogScope string

const (
	AllProducts CatalogScope = ""
	Category    CatalogScope = "category"
	Brand       CatalogScope = "brand"
	Search      CatalogScope = "search"
)

func (filters CatalogFilters) Query(fixed CatalogScope) url.Values {
	values := url.Values{}
	if filters.Search != "" && fixed != Search {
		values.Set("q", filters.Search)
	}
	if filters.Category != "" && fixed != Category {
		values.Set("category", filters.Category)
	}
	if filters.Brand != "" && fixed != Brand {
		values.Set("brand", filters.Brand)
	}
	if filters.Available {
		values.Set("available", "true")
	}
	if filters.Color != "" {
		values.Set("color", filters.Color)
	}
	if filters.View == ListView {
		values.Set("view", ListView)
	}
	return values
}

type CatalogListing struct {
	Page             *pagination.Paginator[Card]
	Categories       []catalog.TaxonomyChoice
	Brands           []catalog.TaxonomyChoice
	SelectedBrand    *catalog.PublicBrand
	SelectedCategory *catalog.PublicCategory
	Colors           []string
}

func ListProducts(ctx context.Context, filters CatalogFilters, page pagination.Page, fixed CatalogScope, tiers []customergroups.Tier) (CatalogListing, error) {
	nested := db.From(ctx).InTransaction()
	return db.TransactionValue(ctx, func(ctx context.Context) (CatalogListing, error) {
		if !nested {
			if _, err := db.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
				return CatalogListing{}, err
			}
		}
		return catalogListing(ctx, filters, page, fixed, tiers)
	})
}

func catalogListing(ctx context.Context, filters CatalogFilters, page pagination.Page, fixed CatalogScope, tiers []customergroups.Tier) (CatalogListing, error) {
	var result CatalogListing
	locale := shoplocale.Current(ctx)
	if fixed == Category {
		category, err := catalog.ReadPublicCategory(ctx, catalog.ActiveCategories.WhereEq("slug", filters.Category), locale)
		if err != nil || category == nil {
			return result, err
		}
		result.SelectedCategory = category
	}

	scope := catalog.PublicProducts
	if filters.Category != "" {
		branch, err := catalog.CategoryBranch(ctx, filters.Category)
		if err != nil {
			return CatalogListing{}, err
		}
		scope = catalog.ProductsInCategories(scope, branch)
	}
	query := scope
	if filters.Search != "" {
		query = query.WhereRaw(`(
			strpos(lower(`+ProductName(locale)+` || ' ' || catalog_products.model || ' ' || `+
			ProductDescription(locale, shoplocale.For(ctx).Primary)+`), lower(?)) > 0
			OR EXISTS (SELECT 1 FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active
				AND strpos(lower(v.sku), lower(?)) > 0)
		)`, filters.Search, filters.Search)
	}
	var facetProducts *db.Query
	if fixed == Search {
		facetProducts = catalog.PublicProducts
	}
	if filters.Brand != "" {
		brand := catalog.ActiveBrands.WhereEq("slug", filters.Brand)
		query = query.WhereIn("brand_id", brand.Select("id"))
		if fixed != Search {
			selected, err := catalog.ReadPublicBrand(ctx, brand, locale)
			if err != nil {
				return result, err
			}
			result.SelectedBrand = selected
			if fixed == Brand && selected == nil {
				return result, nil
			}
		}
		if fixed == Brand {
			facetProducts = catalog.PublicProducts.WhereIn("brand_id", brand.Select("id"))
		}
	}
	if filters.Available {
		query = query.WhereRaw(catalog.AvailabilityExpression)
	}
	present, err := db.Table("catalog_variants AS v").Join("catalog_products AS p", "p.id", "=", "v.product_id").
		Join("catalog_product_options AS po", "po.product_id", "=", "v.product_id").Join("catalog_options AS o", "o.id", "=", "po.option_id").
		WhereEq("o.kind", catalog.OptionColor).WhereEq("v.active", true).WhereIn("v.product_id", query.Select("id")).
		SelectRaw("DISTINCT catalog_swatch_family((v.value_ids ->> (po.position - 1))::bigint, p.brand_id) AS family").Get[*string](ctx)
	if err != nil {
		return result, err
	}
	result.Colors = []string{}
	for _, family := range ColorFamilies {
		if family == filters.Color || slices.ContainsFunc(present, func(found *string) bool { return found != nil && *found == family }) {
			result.Colors = append(result.Colors, family)
		}
	}
	if filters.Color != "" {
		query = query.WhereRaw(colorFilter, filters.Color)
	}
	total, err := query.Count(ctx)
	if err != nil {
		return result, err
	}
	page.Number = min(max(1, page.Number), max(1, (total+page.Size-1)/page.Size))
	cards, err := Cards(ctx, query).OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id").
		Limit(page.Size).Offset(page.Offset()).Get[Card](ctx)
	if err != nil {
		return result, err
	}
	if err := PrepareCards(ctx, cards, "", tiers); err != nil {
		return result, err
	}
	values := filters.Query(fixed)
	values.Set("per_page", strconv.Itoa(page.Size))
	result.Page = pagination.New(cards, total, page).Appends(values)
	var relevant []int64
	if facetProducts != nil {
		relevant, err = facetProducts.WhereNotNull("category_id").Select("category_id").
			Union(catalog.ProductCategories.WhereIn("product_id", facetProducts.Select("id")).Select("category_id")).Get[int64](ctx)
		if err != nil {
			return result, err
		}
		if relevant == nil {
			relevant = []int64{}
		}
	}
	result.Categories, err = catalog.NavigationCategories(ctx, locale, filters.Category, relevant)
	if err != nil {
		return result, err
	}
	if fixed == Brand {
		result.Brands = []catalog.TaxonomyChoice{}
		return result, nil
	}
	brands := catalog.ActiveBrands
	if filters.Category != "" && fixed != Search {
		brands = brands.WhereIn("id", scope.WhereNotNull("brand_id").Select("brand_id"))
	}
	name := catalog.BrandName(locale)
	leading := brands.Select("id").OrderBy("sort_order").OrderByRaw("lower(" + name + ")").OrderBy("id").Limit(1000)
	result.Brands, err = brands.WhereGroup(func(q *db.Query) *db.Query {
		return q.WhereIn("id", leading).OrWhere("slug", "=", filters.Brand)
	}).Select("slug").SelectRaw(name + " AS name").OrderBy("sort_order").OrderByRaw("lower(" + name + ")").OrderBy("id").Get[catalog.TaxonomyChoice](ctx)
	return result, err
}
