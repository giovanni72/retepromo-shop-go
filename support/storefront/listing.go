package storefront

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/pagination"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/shoplocale"
)

const DefaultCatalogPageSize = 21

type CatalogFilters struct {
	Search    string `json:"q"`
	Category  string `json:"category"`
	Brand     string `json:"brand"`
	Available bool   `json:"available"`
	Color     string `json:"color"`
	View      string `json:"view"`
}

// ColorFamilies are the hues catalog_color_families can return, in the order the filter shows them.
var ColorFamilies = []string{"white", "black", "grey", "beige", "brown", "red", "pink", "orange", "yellow", "green", "light-blue", "blue", "purple", "multi"}

// colorFilter keeps products with a colour of the family; a bicolour counts for each of its hues.
const colorFilter = `EXISTS (SELECT 1 FROM catalog_product_colors pc WHERE pc.product_id = catalog_products.id AND pc.families @> ARRAY[?]::text[])`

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
		// A literal contains match, including user-entered LIKE metacharacters.
		pattern := catalog.ContainsPattern(filters.Search)
		textMatches := db.Table("catalog_products").Select("id").WhereRaw(
			"lower("+ProductName(locale)+" || ' ' || catalog_products.model || ' ' || "+
				ProductDescription(locale, shoplocale.For(ctx).Primary)+") LIKE lower(?) ESCAPE '!'", pattern)
		skuMatches := db.Table("catalog_variants").Select("product_id").WhereRaw("active").WhereContains("sku", filters.Search)
		query = query.WhereIn("id", textMatches.Union(skuMatches))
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
	selection, err := listingPage(ctx, query, filters, locale, page)
	if err != nil {
		return result, err
	}
	result.Colors = []string{}
	for _, family := range ColorFamilies {
		if family == filters.Color || slices.Contains(selection.Colors.V, family) {
			result.Colors = append(result.Colors, family)
		}
	}
	total := selection.Total
	page.Number = min(max(1, page.Number), max(1, (total+page.Size-1)/page.Size))
	cards := []Card{}
	if len(selection.IDs.V) > 0 {
		cards, err = Cards(ctx, db.Table("catalog_products").WhereIn("id", selection.IDs.V)).
			OrderBy("sort_order").OrderByRaw("lower(" + ProductName(locale) + ")").OrderBy("id").Get[Card](ctx)
		if err != nil {
			return result, err
		}
	}
	if err := PrepareCards(ctx, cards, "", tiers); err != nil {
		return result, err
	}
	values := filters.Query(fixed)
	if page.Size != DefaultCatalogPageSize || len(values) > 0 {
		values.Set("per_page", strconv.Itoa(page.Size))
	}
	result.Page = pagination.New(cards, total, page).Appends(values)
	var relevant []int64
	if facetProducts != nil {
		// A single visible product suffices to include a category in the menu.
		direct := db.Table("catalog_categories").Select("id").WhereExists(
			facetProducts.WhereColumn("catalog_products.category_id", "=", "catalog_categories.id"))
		linked := catalog.ProductCategories.WhereIn("product_id", facetProducts.Select("id")).Select("category_id")
		relevant, err = direct.Union(linked).Get[int64](ctx)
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

type pageSelection struct {
	Total  int
	Colors db.JSON[[]string]
	IDs    db.JSON[[]int64] `db:"ids"`
}

// Keep one snapshot of matching IDs for the total, color choices and ordered page.
// The color facet includes other colors even when the customer has selected one.
func listingPage(ctx context.Context, query *db.Query, filters CatalogFilters, locale string, page pagination.Page) (pageSelection, error) {
	query = query.Select("id", "sort_order").SelectRaw("lower(" + ProductName(locale) + ") AS title")
	if filters.Color == "" {
		query = query.SelectRaw("true AS selected")
	} else {
		query = query.SelectRaw(colorFilter+" AS selected", filters.Color)
	}
	sql, args, err := query.ToSQL(ctx)
	if err != nil {
		return pageSelection{}, err
	}
	// Without facets PostgreSQL can count separately and stop the ordered index scan early.
	if page.Number <= 1 && locale != "en" && filters.Color == "" && filters.Category == "" &&
		filters.Brand == "" && filters.Search == "" && !filters.Available {
		// Estimates only choose the plan. Totals always use the current snapshot.
		largePlainCatalog, err := db.SelectOne[bool](ctx, `
 SELECT reltuples >= 50000 AND NOT EXISTS (SELECT 1 FROM catalog_product_colors)
 FROM pg_catalog.pg_class WHERE oid = 'catalog_products'::regclass`)
		if err != nil {
			return pageSelection{}, err
		}
		if largePlainCatalog {
			return db.SelectOne[pageSelection](ctx, fmt.Sprintf(`
 WITH candidates AS NOT MATERIALIZED (%s)
 SELECT count(*) AS total, '[]'::json AS colors,
   to_json(ARRAY(SELECT id FROM candidates ORDER BY sort_order,title,id LIMIT %d)) AS ids
 FROM candidates`, sql, page.Size), args...)
		}
	}
	return db.SelectOne[pageSelection](ctx, fmt.Sprintf(`
 WITH candidates AS MATERIALIZED (%s),
 totals AS (SELECT count(*) AS total FROM candidates WHERE selected)
 SELECT total,
   to_json(ARRAY(SELECT DISTINCT unnest(families) FROM (
      SELECT DISTINCT pc.families FROM catalog_product_colors pc JOIN candidates c ON c.id=pc.product_id
      WHERE cardinality(pc.families)>0
   ) palettes)) AS colors,
   to_json(ARRAY(SELECT id FROM candidates WHERE selected ORDER BY sort_order,title,id
      LIMIT %d OFFSET least(%d, greatest(total-1,0)/%d)*%d)) AS ids
 FROM totals`, sql, page.Size, max(0, page.Number-1), page.Size, page.Size), args...)
}
