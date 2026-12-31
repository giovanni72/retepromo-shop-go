package storefront

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/shoplocale"
)

// Use the same priority before pagination, when loading the selected cards and in suggestions.
func searchPriority(locale string, f CatalogFilters) (string, []any) {
	term := f.Search
	name := "lower(" + ProductName(locale) + ")"
	word := strings.ToLower(term)
	head, _, _ := strings.Cut(word, " ")
	forms := []string{regexp.QuoteMeta(word)}
	for _, group := range productTerms {
		if slices.Contains(group, head) {
			forms = group
			break
		}
	}
	const boundary = "([^[:alnum:]]|$)"
	start := "^" + regexp.QuoteMeta(word) + boundary
	whole := "(" + strings.Join(forms, "|") + ")" + boundary
	if f.Words {
		sql, params, _ := wordConditions(term)
		if sql != "" {
			return "CASE WHEN " + name + "=lower(?) THEN 0 WHEN strpos(" + name + ",lower(?))>0 THEN 1 WHEN to_tsvector('simple'," + name + ") @@ (" + sql + ") THEN 2 WHEN " + name + " ~ ? THEN 3 ELSE 4 END", append(append([]any{term, term}, params...), "(^|[^[:alnum:]])"+whole)
		}
	}
	return `CASE WHEN lower(model)=lower(?) THEN 0
 WHEN catalog_products.id IN (SELECT product_id FROM catalog_variants WHERE active AND lower(sku)=lower(?)) THEN 1
 WHEN ` + name + `=lower(?) THEN 2
 WHEN ` + name + ` ~ ? THEN 3
 WHEN ` + name + ` ~ ? THEN 4
 WHEN ` + name + ` ~ ? THEN 5
 WHEN strpos(` + name + `,lower(?))>0 THEN 6
 ELSE 7 END`, []any{term, term, term, start, "^" + whole, "[^[:alnum:]]" + whole, term}
}

func orderedCards(ctx context.Context, query *db.Query, f CatalogFilters) *db.Query {
	q := Cards(ctx, query)
	if f.Search != "" {
		priority, args := searchPriority(shoplocale.Current(ctx), f)
		q = q.OrderByRaw(priority, args...)
	}
	return q.OrderBy("sort_order").OrderByRaw("lower(" + ProductName(shoplocale.Current(ctx)) + ")").OrderBy("id")
}

func searchProducts(ctx context.Context, query *db.Query, f CatalogFilters) *db.Query {
	locale := shoplocale.Current(ctx)
	term := f.Search
	if term != "" && !f.Words && (f.Available || f.Size != "" || f.Color != "") {
		match, args := f.variantFilter(term)
		query = query.WhereRaw(match, args...)
	}
	if f.Product && catalog.IsProductTerm(term) {
		return catalog.ProductMatches(query, term, ProductName(locale), ProductDescription(locale, shoplocale.For(ctx).Primary))
	}
	if f.Words && term != "" && len(strings.Fields(term)) <= 12 {
		return wordMatches(ctx, query, term)
	}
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

// Phrases normally go to the interpreter, except for exact references containing spaces.
func DirectSearch(ctx context.Context, term string) (bool, error) {
	if strings.ContainsFunc(term, unicode.IsSpace) {
		ref, err := headerReference(ctx, term)
		return ref != "", err
	}
	f, err := ResolveHeaderSearch(ctx, CatalogFilters{Search: term}, false)
	if err != nil {
		return false, err
	}
	scope, err := searchScope(ctx, f)
	if err != nil {
		return false, err
	}
	return searchProducts(ctx, scope, f).Exists(ctx)
}

// A correction is considered only after a literal miss. Never rewrite a reference.
var productTerms = [][]string{
	{"t-shirt", "maglietta", "magliette", "tshirt", "t-shirts", "tees", "t shirt"},
	{"felpa", "felpe", "sweatshirt", "sweatshirts"},
	{"zaino", "zaini", "backpack", "backpacks"},
	{"borraccia", "borracce", "bottle", "bottles"},
	{"cappellino", "cappellini", "berretto", "berretti", "cap", "caps"},
	{"penna", "penne", "pen", "pens"},
	{"borsa", "borse", "bag", "bags"},
	{"ombrello", "ombrelli", "umbrella", "umbrellas"},
	{"polo", "polos"},
	{"tazza", "tazze", "mug", "mugs"},
	{"giacca", "giacche", "jacket", "jackets"},
	{"shopper", "borsa spesa", "borse spesa", "borsa della spesa", "shopping bag", "shopping bags", "sporta"},
	{"chiavetta usb", "chiavette usb", "pen drive", "pendrive", "memoria usb", "usb stick", "flash drive"},
	{"power bank", "powerbank", "batteria portatile", "batterie portatili", "caricatore portatile"},
	{"lanyard", "lanyards", "cordino", "cordini", "portabadge", "porta badge"},
	{"block notes", "blocco appunti", "blocchi appunti", "notes", "taccuino", "taccuini", "notepad"},
	{"cotone", "cotton"}, {"acciaio", "steel"}, {"alluminio", "aluminium", "aluminum"}, {"poliestere", "polyester"},
	{"termica", "termiche", "termico", "termici", "thermal"},
	{"cappuccio", "hood", "hooded"}, {"bambino", "bambina", "bambini", "kids", "child", "children"},
}

func alternatives(term string) []string {
	word := strings.ToLower(term)
	if strings.ContainsAny(word, "0123456789") {
		return nil
	}
	for _, group := range productTerms {
		for _, name := range group {
			if word == name {
				return group
			}
		}
	}
	// "sporta" is one letter away from "sport", a word of its own.
	if len(word) >= 5 && !strings.Contains(word, " ") {
		for _, group := range productTerms {
			for _, name := range group {
				if len(name) >= 5 && name != "sporta" && !strings.Contains(name, " ") && word[0] == name[0] && nearWord(word, name) {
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
		condition, args := f.colorFilter()
		q = q.WhereRaw(condition, args...)
	} else if f.Size != "" {
		condition, args := f.variantFilter("")
		q = q.WhereRaw(condition, args...)
	} else if f.Available {
		q = q.WhereRaw(catalog.AvailabilityExpression)
	}
	return q, nil
}

func ResolveHeaderSearch(ctx context.Context, f CatalogFilters, inferred bool) (CatalogFilters, error) {
	f.Product = false
	f.Words = false
	original := f.Search
	ref, err := headerReference(ctx, original)
	if err != nil {
		return f, err
	}
	if ref != "" {
		return resolveParsed(ctx, f, ref, inferred)
	}
	var first CatalogFilters
	var tried []CatalogFilters
	for i, reading := range headerReadings {
		parsed, err := parseHeader(ctx, f, reading)
		if err != nil {
			return f, err
		}
		if slices.Contains(tried, parsed) {
			continue
		}
		tried = append(tried, parsed)
		resolved := parsed
		if parsed.Search != "" {
			if !strings.EqualFold(original, parsed.Search) {
				ref, err = headerReference(ctx, parsed.Search)
				if err != nil {
					return f, err
				}
			}
			resolved, err = resolveParsed(ctx, parsed, ref, inferred)
			ref = ""
			if err != nil {
				return f, err
			}
		}
		if i == 0 {
			first = resolved
			if parsed.Brand == f.Brand && parsed.Category == f.Category && parsed.Color == f.Color && parsed.Size == f.Size && parsed.Available == f.Available {
				return first, nil
			}
		}
		scope, err := searchScope(ctx, resolved)
		if err != nil {
			return f, err
		}
		found, err := searchProducts(ctx, scope, resolved).Exists(ctx)
		if err != nil {
			return f, err
		}
		if found {
			return resolved, nil
		}
	}
	return first, nil
}

func resolveParsed(ctx context.Context, f CatalogFilters, ref string, inferred bool) (CatalogFilters, error) {
	if ref != "" {
		f.Search = ref
		f.Words = false
		f.Product = catalog.IsProductTerm(ref)
		if inferred {
			return resolveTerms(ctx, f, nil, true)
		}
		return f, nil
	}
	var terms []string
	if !f.Product && !f.Words {
		terms = alternatives(f.Search)
	}
	if len(terms) == 0 && !inferred {
		return f, nil
	}
	return resolveTerms(ctx, f, terms, inferred)
}

func resolveTerms(ctx context.Context, f CatalogFilters, terms []string, inferred bool) (CatalogFilters, error) {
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
		candidate := f
		candidate.Search = term
		if i > 0 {
			candidate.Product = catalog.IsProductTerm(term)
		}
		ok, err := searchProducts(ctx, scope, candidate).Exists(ctx)
		if err != nil {
			return f, err
		}
		if !ok && wider != nil {
			ok, err = searchProducts(ctx, wider, candidate).Exists(ctx)
			if err != nil {
				return f, err
			}
			if ok {
				candidate.Category = ""
				scope = wider
			}
		}
		if !ok {
			continue
		}
		if !candidate.Product && slices.Contains(terms, strings.ToLower(term)) {
			// Keep the existing literal URL when expanding the spelling adds no results.
			locale := shoplocale.Current(ctx)
			text := ProductName(locale) + " || ' ' || " + ProductDescription(locale, shoplocale.For(ctx).Primary)
			candidate.Words, err = wordMatches(ctx, scope, term).WhereRaw("strpos(lower("+text+"),lower(?))=0", term).Exists(ctx)
		}
		return candidate, err
	}
	return f, nil
}
