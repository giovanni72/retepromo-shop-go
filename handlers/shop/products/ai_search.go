package products

import (
	"regexp"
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
	if f.Chat != "" && !services.From(r).CommercialAssistant && shops.CurrentCatalogOperator(r) == nil {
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
	brands, err := catalog.ActiveBrands.Select("slug").SelectRaw(catalog.BrandName(f.Locale) + " AS name").OrderBy("id").Limit(1000).Get[catalog.TaxonomyChoice](r)
	if err != nil {
		return web.Fail(err)
	}
	titles, err := catalog.PublicProducts.SelectRaw(storefront.ProductName(f.Locale)).OrderBy("id").Limit(160).Get[string](r)
	if err != nil {
		return web.Fail(err)
	}
	seen := map[string]bool{}
	for _, title := range titles {
		for _, word := range titleWord.FindAllString(strings.ToLower(title), -1) {
			if len(word) <= 32 && !seen[word] && len(in.Terms) < 100 {
				in.Terms = append(in.Terms, word)
				seen[word] = true
			}
		}
	}
	var cats, marks map[string]string
	in.Categories, cats = choices(categories, in.Query, 50, false)
	in.Brands, marks = choices(brands, in.Query, 20, true)
	return web.JSON(map[string]any{"input": in, "categories": cats, "brands": marks}).WithHeader("Cache-Control", "no-store")
}
