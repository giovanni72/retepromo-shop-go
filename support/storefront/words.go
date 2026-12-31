package storefront

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/shoplocale"
)

var dimensionTerm = regexp.MustCompile(`^([0-9]+)x([0-9]+)(?:x([0-9]+))?(cm|mm|m)?$`)
var partialWord = regexp.MustCompile(`^\pL{2,}$`)

// Keep the dictionary bounded and bind every word separately. PostgreSQL parses
// punctuation as text, never as operators supplied by the visitor.
func wordConditions(term string) (string, []any, []string) {
	words := strings.Fields(strings.ToLower(term))
	var conditions, patterns []string
	var args []any
	for len(words) > 0 {
		group, known := []string{words[0]}, false
		consumed := 1
		for n := min(3, len(words)); n > 0; n-- {
			phrase := strings.Join(words[:n], " ")
			if forms := alternatives(phrase); len(forms) > 0 {
				group, known = forms, true
				if !slices.Contains(forms, phrase) {
					group = append(slices.Clone(forms), phrase)
				}
				consumed = n
				break
			}
		}
		word := words[0]
		words = words[consumed:]
		switch word {
		case "in", "da", "di", "con", "per", "a", "e", "the", "with", "for":
			continue
		}
		if m := measure.FindStringSubmatch(word); m != nil {
			unit := m[2]
			if unit == "g" || unit == "gr" {
				unit = "gr?"
			}
			patterns = append(patterns, `(^|[^[:digit:].,])`+strings.NewReplacer(".", "[.,]", ",", "[.,]").Replace(m[1])+`[[:space:]]*`+unit+`([^[:alnum:]]|$)`)
			continue
		}
		if m := dimensionTerm.FindStringSubmatch(word); m != nil {
			size := m[1] + `[[:space:]]*[x×][[:space:]]*` + m[2]
			if m[3] != "" {
				size += `[[:space:]]*[x×][[:space:]]*` + m[3]
			}
			patterns = append(patterns, `(^|[^[:digit:]])`+size+`[[:space:]]*`+m[4]+`([^[:alnum:]]|$)`)
			continue
		}
		var options []string
		for _, form := range group {
			options = append(options, "phraseto_tsquery('simple',?)")
			args = append(args, form)
		}
		// The last word may still be being typed.
		if len(words) == 0 && !known && partialWord.MatchString(word) {
			options = append(options, "to_tsquery('simple',?)")
			args = append(args, word+":*")
		}
		conditions = append(conditions, "("+strings.Join(options, " || ")+")")
	}
	return strings.Join(conditions, " && "), args, patterns
}

// possibleReferences lists the words and short phrases that could be a complete SKU.
func possibleReferences(term string) []string {
	words := strings.Fields(strings.ToLower(term))
	var refs []string
	for i := range words {
		for n := 1; n <= min(4, len(words)-i); n++ {
			refs = append(refs, strings.Join(words[i:i+n], " "))
		}
	}
	return refs
}

func wordMatches(ctx context.Context, q *db.Query, term string) *db.Query {
	locale := shoplocale.Current(ctx)
	name := ProductName(locale)
	description := ProductDescription(locale, shoplocale.For(ctx).Primary)
	text := name + " || ' ' || " + description
	sql, args, patterns := wordConditions(term)
	if sql == "" && len(patterns) == 0 {
		return q.WhereRaw("false")
	}
	if sql != "" {
		// Keep this expression aligned with the catalog_search_words index.
		searchable := name + " || ' ' || catalog_products.model || ' ' || " + description
		matches := db.Table("catalog_products").Select("id").WhereRaw("to_tsvector('simple',"+searchable+") @@ ("+sql+")", args...)
		skus := db.Table("catalog_products").Select("catalog_products.id").
			Join("catalog_variants AS v", "v.product_id", "=", "catalog_products.id").
			WhereRaw("v.active AND lower(v.sku)=ANY(?::text[])", possibleReferences(term)).
			WhereRaw("to_tsvector('simple',"+searchable+" || ' ' || v.sku) @@ ("+sql+")", args...)
		q = q.WhereIn("id", matches.Union(skus))
	}
	for _, pattern := range patterns {
		q = q.WhereRaw("("+text+") ~* ?", pattern)
	}
	// Do not mistake an explicit accessory request for the product it fits.
	words := strings.Fields(strings.ToLower(term))
	for i, word := range words {
		if forms := alternatives(word); len(forms) > 0 && catalog.IsProductTerm(forms[0]) && !slices.Contains(forms, word) {
			words[i] = forms[0]
		}
	}
	request := strings.Join(words, " ")
	if kind, _ := catalog.ResolveProductSearch(request, "", ""); kind != "" && !strings.Contains(request, "pen drive") {
		q = catalog.ProductMatches(q, kind, name, description)
	}
	return q
}
