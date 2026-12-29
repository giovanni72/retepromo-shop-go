package products

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/internal/shops"
	"app/services"
	"app/support/catalog"
	"app/support/shoplocale"
	"app/support/storefront"
)

type SearchVocabulary struct{}

// The coordinator has already verified the model and the installed modules.
func (SearchVocabulary) Index(r *web.Request) *web.Response {
	if !services.From(r).AISearch {
		return web.Abort(404)
	}
	return web.JSON(map[string]bool{"enabled": true, "assistant": assistantAvailable(r)}).WithHeader("Cache-Control", "private, no-store")
}

var titleWord = regexp.MustCompile(`[\pL]{2,}(?:-[\pL]+)*|[tT]-[sS][hH][iI][rR][tT]`)
var nonWord = regexp.MustCompile(`[^\pL\pN]+`)

func normalizedPhrase(s string) string {
	return " " + strings.TrimSpace(nonWord.ReplaceAllString(strings.ToLower(s), " ")) + " "
}

func choices(items []catalog.TaxonomyChoice, query string, limit int, exact bool) ([]string, map[string]string) {
	names := []string{}
	slugs := map[string]string{}
	phrase := normalizedPhrase(query)
	for _, item := range items {
		name := strings.TrimSpace(item.Name)
		if name == "" || len(name) > 64 {
			continue
		}
		match := strings.Contains(phrase, normalizedPhrase(name))
		if exact && !match {
			continue
		}
		if _, ok := slugs[name]; ok {
			slugs[name] = ""
			continue
		}
		slugs[name] = item.Slug
		if match {
			names = append([]string{name}, names...)
		} else if len(names) < limit {
			names = append(names, name)
		}
	}
	names = names[:min(limit, len(names))]
	selected := make(map[string]string, len(names))
	for _, name := range names {
		selected[name] = slugs[name]
	}
	return names, selected
}

func (SearchVocabulary) Store(r *web.Request) *web.Response {
	if !services.From(r).AISearch && shops.CurrentCatalogOperator(r) == nil {
		return web.Abort(404)
	}
	f, err := r.Bind[struct {
		Query  string `json:"q"`
		Locale string `json:"locale"`
		Chat   string `json:"chat"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if f.Chat != "" && !assistantAvailable(r) {
		return web.Abort(404)
	}
	in := shopmodules.SearchInput{Chat: f.Chat, Query: strings.TrimSpace(f.Query), Terms: []string{}}
	if !in.Valid() || !shoplocale.Known(f.Locale) {
		return web.Abort(422)
	}
	var relevant []int64
	if f.Chat != "" {
		in.Query = shopmodules.GroupedAmounts(in.Query, f.Locale)
		visible := catalog.PublicProducts
		relevant, err = catalog.ProductCategories.WhereIn("product_id", visible.Select("id")).Distinct().Select("category_id").Get[int64](r)
		if err != nil {
			return web.Fail(err)
		}
		if relevant == nil {
			relevant = []int64{}
		}
	}
	categories, err := catalog.NavigationCategories(r, f.Locale, "", relevant)
	if err != nil {
		return web.Fail(err)
	}
	brandName := catalog.BrandName(f.Locale)
	brands, err := catalog.ActiveBrands.Select("slug").SelectRaw(brandName+" AS name").
		WhereRaw("strpos(?, ' ' || trim(regexp_replace(lower("+brandName+"), '[^[:alnum:]]+', ' ', 'g')) || ' ') > 0", normalizedPhrase(in.Query)).
		OrderBy("id").Get[catalog.TaxonomyChoice](r)
	if err != nil {
		return web.Fail(err)
	}
	in.Terms, err = productTerms(r, f.Locale, in.Query, in.Chat == "" && len(strings.Fields(in.Query)) == 1)
	if err != nil {
		return web.Fail(err)
	}
	var cats, marks map[string]string
	in.Categories, cats = choices(categories, in.Query, 50, false)
	in.Brands, marks = choices(brands, in.Query, 20, true)
	fitVocabulary(&in)
	return web.JSON(map[string]any{"input": in, "categories": cats, "brands": marks, "locale": f.Locale}).WithHeader("Cache-Control", "no-store")
}

// Search the indexed names before sampling recent titles. Always return words
// from visible localized titles, never promote raw customer input to a filter.
func productTerms(ctx context.Context, locale, query string, singleWord bool) ([]string, error) {
	words := titleWord.FindAllString(strings.ToLower(query), -1)
	slices.SortStableFunc(words, func(a, b string) int { return len(b) - len(a) })
	stems := []string{}
	for _, word := range words {
		r := []rune(word)
		if len(r) < 3 || len(word) > 32 {
			continue
		}
		if locale == "it" && len(r) > 4 && strings.ContainsRune("aeio", r[len(r)-1]) {
			word = string(r[:len(r)-1])
		}
		if !slices.Contains(stems, word) {
			stems = append(stems, word)
		}
		if len(stems) == 8 {
			break
		}
	}
	titles := []string{}
	name := storefront.ProductName(locale)
	for _, stem := range stems {
		pattern := "%" + stem + "%"
		products := catalog.PublicProducts
		if locale == "it" {
			products = products.WhereRaw("lower(catalog_products.name) LIKE ?", pattern)
		} else {
			products = products.WhereRaw("(lower(catalog_products.name) LIKE ? OR id IN (SELECT entity_id FROM catalog_products_translations WHERE locale=? AND lower(name) LIKE ?))", pattern, locale, pattern).
				WhereRaw("lower("+name+") LIKE ?", pattern)
		}
		hits, err := products.SelectRaw(name).OrderByDesc("id").Limit(12).Get[string](ctx)
		if err != nil {
			return nil, err
		}
		titles = append(titles, hits...)
	}
	// A synonym may have no letters in common with the product and the latest
	// imports can all belong to a different family.
	if singleWord && len(titles) == 0 {
		frequent, err := catalog.PublicProducts.SelectRaw("lower(split_part(btrim(" + name + "), ' ', 1)) AS first_word").
			GroupBy("first_word").OrderByRaw("count(*) DESC").OrderBy("first_word").Limit(48).Get[string](ctx)
		if err != nil {
			return nil, err
		}
		titles = append(titles, frequent...)
	}
	recent, err := catalog.PublicProducts.SelectRaw(name).OrderByDesc("id").Limit(64).Get[string](ctx)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	matches, others := []string{}, []string{}
	for _, title := range append(titles, recent...) {
		for _, word := range titleWord.FindAllString(strings.ToLower(title), -1) {
			if len(word) > 32 || seen[word] {
				continue
			}
			seen[word] = true
			if slices.ContainsFunc(stems, func(stem string) bool { return strings.Contains(word, stem) }) {
				matches = append(matches, word)
			} else {
				others = append(others, word)
			}
		}
	}
	terms := append(matches, others...)
	return terms[:min(len(terms), 100)], nil
}

func fitVocabulary(in *shopmodules.SearchInput) {
	// Keep the most relevant matches within the worker's JSON input budget.
	for {
		data, _ := json.Marshal(in)
		if len(data) <= 6000 {
			return
		}
		switch {
		case len(in.Terms) > 16:
			in.Terms = in.Terms[:len(in.Terms)-8]
		case len(in.Categories) > 1:
			in.Categories = in.Categories[:len(in.Categories)-1]
		case len(in.Brands) > 1:
			in.Brands = in.Brands[:len(in.Brands)-1]
		default:
			return
		}
	}
}
