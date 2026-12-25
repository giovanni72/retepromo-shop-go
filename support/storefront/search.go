package storefront

import (
	"context"
	"strings"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/shoplocale"
)

const codeRank = `CASE WHEN lower(model)=lower(?) THEN 0
 WHEN EXISTS (SELECT 1 FROM catalog_variants v WHERE v.product_id=catalog_products.id AND v.active AND lower(v.sku)=lower(?)) THEN 1 ELSE 2 END`

func orderedCards(ctx context.Context, query *db.Query, term string) *db.Query {
	q := Cards(ctx, query)
	if term != "" {
		q = q.OrderByRaw(codeRank, term, term)
	}
	return q.OrderBy("sort_order").OrderByRaw("lower(" + ProductName(shoplocale.Current(ctx)) + ")").OrderBy("id")
}

func matchingProducts(ctx context.Context, query *db.Query, term string) *db.Query {
	locale := shoplocale.Current(ctx)
	if term != "" {
		// A literal contains match, including user-entered LIKE metacharacters.
		pattern := catalog.ContainsPattern(term)
		textMatches := db.Table("catalog_products").Select("id").WhereRaw(
			"lower("+ProductName(locale)+" || ' ' || catalog_products.model || ' ' || "+
				ProductDescription(locale, shoplocale.For(ctx).Primary)+") LIKE lower(?) ESCAPE '!'", pattern)
		skuMatches := db.Table("catalog_variants").Select("product_id").WhereRaw("active").WhereContains("sku", term)
		query = query.WhereIn("id", textMatches.Union(skuMatches))
	}

	return query
}

// A correction is considered only after a literal miss. Never rewrite a reference.
var productTerms = [][]string{
	{"t-shirt", "maglietta", "magliette", "tshirt", "t-shirts", "tees"},
	{"felpa", "felpe", "sweatshirt", "sweatshirts"},
	{"zaino", "zaini", "backpack", "backpacks"},
	{"borraccia", "borracce", "bottle", "bottles"},
	{"cappellino", "cappellini", "berretto", "berretti", "caps"},
	{"penna", "penne", "pen", "pens"},
	{"borsa", "borse", "bag", "bags"},
	{"ombrello", "ombrelli", "umbrella", "umbrellas"},
	{"polo", "polos"},
	{"tazza", "tazze", "mug", "mugs"},
	{"giacca", "giacche", "jacket", "jackets"},
}

func alternatives(term string) []string {
	word := strings.ToLower(term)
	if strings.ContainsAny(word, "0123456789 ") {
		return nil
	}
	for _, group := range productTerms {
		for _, name := range group {
			if word == name {
				return group
			}
		}
	}
	if len(word) >= 5 {
		for _, group := range productTerms {
			for _, name := range group {
				if len(name) >= 5 && nearWord(word, name) {
					return group
				}
			}
		}
	}
	return nil
}

func nearWord(a, b string) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	if len(a)-len(b) > 1 {
		return false
	}
	for i := 0; i < len(b); i++ {
		if a[i] == b[i] {
			continue
		}
		if len(a) > len(b) {
			return a[i+1:] == b[i:]
		}
		return a[i+1:] == b[i+1:] || (i+1 < len(b) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:])
	}
	return true
}

func searchScope(ctx context.Context, f CatalogFilters) (*db.Query, error) {
	q := catalog.PublicProducts
	if f.Category != "" {
		ids, err := catalog.CategoryBranch(ctx, f.Category)
		if err != nil {
			return nil, err
		}
		q = catalog.ProductsInCategories(q, ids)
	}
	if f.Brand != "" {
		q = q.WhereIn("brand_id", catalog.ActiveBrands.WhereEq("slug", f.Brand).Select("id"))
	}
	if f.Color != "" {
		q = q.WhereRaw(colorFilter, f.Color)
	}
	if f.Available {
		q = q.WhereRaw(catalog.AvailabilityExpression)
	}
	return q, nil
}

func ResolveHeaderSearch(ctx context.Context, f CatalogFilters, inferred bool) (CatalogFilters, error) {
	terms := alternatives(f.Search)
	if len(terms) == 0 && !inferred {
		return f, nil
	}
	scope, err := searchScope(ctx, f)
	if err != nil {
		return f, err
	}
	var wider *db.Query
	if inferred && f.Category != "" {
		without := f
		without.Category = ""
		wider, err = searchScope(ctx, without)
		if err != nil {
			return f, err
		}
	}
	for i, term := range append([]string{f.Search}, terms...) {
		if i > 0 && strings.EqualFold(term, f.Search) {
			continue
		}
		// Test the same product term before considering any synonym.
		ok, err := matchingProducts(ctx, scope, term).Exists(ctx)
		if err != nil {
			return f, err
		}
		if ok {
			f.Search = term
			return f, nil
		}
		if wider != nil {
			ok, err = matchingProducts(ctx, wider, term).Exists(ctx)
			if err != nil {
				return f, err
			}
			if ok {
				f.Category = ""
				f.Search = term
				return f, nil
			}
		}
	}
	return f, nil
}

func Suggestions(ctx context.Context, term string) ([]Card, error) {
	f, err := ResolveHeaderSearch(ctx, CatalogFilters{Search: term}, false)
	if err != nil {
		return nil, err
	}
	return orderedCards(ctx, matchingProducts(ctx, catalog.PublicProducts, f.Search), f.Search).Limit(5).Get[Card](ctx)
}
