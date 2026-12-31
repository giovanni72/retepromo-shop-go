package storefront

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/db"

	"app/services"
	"app/support/catalog"
	"app/support/shoplocale"
)

var (
	sizeTerm   = regexp.MustCompile(`^(?:x{0,3}[ls]|m|[2-6]xl|[0-9]{2})$`)
	measure    = regexp.MustCompile(`^([0-9]+(?:[.,][0-9]+)?)(ml|cl|l|cm|mm|m|kg|gr?|mah|gb)$`)
	dimensions = regexp.MustCompile(`\b[0-9]+\s*[x×]\s*[0-9]+(?:\s*[x×]\s*[0-9]+)?(?:\s*(?:cm|mm|m))?\b`)
	units      = regexp.MustCompile(`\b([0-9]+(?:[.,][0-9]+)?)\s+(ml|cl|l|cm|mm|m|kg|gr?|mah|gb)\b`)
)

func ValidSize(size string) bool { return size == "" || sizeTerm.MatchString(strings.ToLower(size)) }

const sizeJoins = ` JOIN catalog_product_options po ON po.product_id=v.product_id
 JOIN catalog_options o ON o.id=po.option_id
 JOIN catalog_option_values ov ON ov.id=(v.value_ids->>(po.position-1))::bigint AND ov.option_id=o.id`
const sizeCondition = ` AND o.kind<>'color' AND lower(o.name) IN ('taglia','taglie','misura','misure','size','sizes') AND lower(ov.name)=lower(`

// For an exact SKU, evaluate stock, colour and size only on those SKU rows.
// Keep the lookup independent of the outer catalogue scan.
func (f CatalogFilters) variantFilter(sku string) (string, []any) {
	var args []any
	sql := "SELECT v.product_id FROM catalog_variants v"
	if sku != "" {
		sql += " JOIN catalog_products ON catalog_products.id=v.product_id"
	}
	if f.Size != "" {
		sql += sizeJoins
	}
	sql += " WHERE v.active"
	if sku == "" {
		sql += " AND v.product_id=catalog_products.id"
	}
	if f.Size != "" {
		sql += sizeCondition + "?)"
		args = append(args, f.Size)
	}
	if f.Available {
		sql += " AND " + catalog.VariantAvailable
	}
	if sku == "" {
		return "EXISTS (" + sql + ")", args
	}
	sql += " AND lower(v.sku)=lower(?)"
	args = append(args, sku)
	if f.Color != "" {
		sql += ` AND EXISTS (SELECT FROM catalog_product_colors pc WHERE pc.product_id=v.product_id
 AND pc.value_id=(v.value_ids->>(pc.position-1))::bigint AND pc.families @> ARRAY[?]::text[])`
		args = append(args, f.Color)
	}
	return `(lower(model)=lower(?) OR catalog_products.id NOT IN (
 SELECT product_id FROM catalog_variants WHERE active AND lower(sku)=lower(?)
 EXCEPT ` + sql + "))", append([]any{sku, sku}, args...)
}

// Prefer a literal model or SKU. Only collapse separators for unambiguous references containing digits.
func headerReference(ctx context.Context, term string) (string, error) {
	compact := strings.NewReplacer("-", "", " ", "", "_", "", ".", "", "/", "").Replace(term)
	matches := db.Table("catalog_products").Select("id", "model").WhereRaw("lower(translate(model,' -_./',''))=lower(?)", compact)
	variants := db.Table("catalog_variants").Select("product_id", "sku").WhereRaw("active AND lower(translate(sku,' -_./',''))=lower(?)", compact)
	refs, err := db.TableSub(matches.Union(variants), "refs").Select("model").WhereIn("id", catalog.PublicProducts.Select("id")).OrderByRaw("lower(model)=lower(?) DESC", term).Limit(2).Get[string](ctx)
	if err != nil || len(refs) == 0 {
		return "", err
	}
	if strings.EqualFold(refs[0], term) {
		return term, nil
	}
	if len(refs) == 1 && len(compact) >= 3 && strings.ContainsFunc(term, unicode.IsDigit) && utf8.RuneCountInString(refs[0]) <= 120 {
		return refs[0], nil
	}
	return "", nil
}

func applyAliases(phrase string, shared, local []catalog.SearchAlias) string {
	aliases := map[string]string{}
	for _, list := range [][]catalog.SearchAlias{shared, local} {
		for _, e := range list {
			aliases[e.Alias] = e.Term
		}
	}
	if len(aliases) == 0 {
		return phrase
	}
	words := strings.Fields(phrase)
	var result []string
	for len(words) > 0 {
		name, n := words[0], 1
		for count := min(5, len(words)); count > 0; count-- {
			if term := aliases[strings.Join(words[:count], " ")]; term != "" {
				name, n = term, count
				break
			}
		}
		result = append(result, name)
		words = words[n:]
	}
	if text := strings.Join(result, " "); utf8.RuneCountInString(text) <= 120 {
		return text
	}
	return phrase
}

func matchingTaxonomy(ctx context.Context, q *db.Query, name, phrase string) (catalog.TaxonomyChoice, error) {
	rows, err := q.Select("slug").SelectRaw("lower(trim("+name+")) AS label").
		WhereRaw("length(trim("+name+"))>=2 AND strpos(?, ' '||lower(trim("+name+"))||' ')>0", " "+phrase+" ").
		OrderByRaw("length(trim(" + name + ")) DESC").OrderBy("slug").Limit(2).Get[struct{ Slug, Label string }](ctx)
	if err != nil || len(rows) == 0 || len(rows) == 2 && len(rows[0].Label) == len(rows[1].Label) {
		return catalog.TaxonomyChoice{}, err
	}
	return catalog.TaxonomyChoice{Name: rows[0].Label, Slug: rows[0].Slug}, nil
}

func withoutPhrase(s, phrase string) string {
	return strings.TrimSpace(strings.Replace(" "+s+" ", " "+phrase+" ", " ", 1))
}

// headerReading selects which words of a phrase may become filters.
type headerReading struct{ taxonomy, color, variant bool }

// A word can name a filter or be part of the product's own name. Later readings
// are tried only when the filters inferred by the previous ones find nothing.
var headerReadings = []headerReading{
	{taxonomy: true, color: true, variant: true},
	{color: true, variant: true},
	{taxonomy: true, variant: true},
	{},
}

func parseHeader(ctx context.Context, f CatalogFilters, reading headerReading) (CatalogFilters, error) {
	original := f.Search
	phrase := catalog.SearchPhrase(original)
	dict, err := catalog.Dictionary(ctx)
	if err != nil {
		return f, err
	}
	shared, _ := services.From(ctx).SharedSearchAliases(ctx)
	phrase = applyAliases(phrase, shared, dict.Entries.V)
	locale := shoplocale.Current(ctx)
	if reading.taxonomy && f.Brand == "" {
		brand, err := matchingTaxonomy(ctx, catalog.ActiveBrands, catalog.BrandName(locale), phrase)
		if err != nil {
			return f, err
		}
		if brand.Slug != "" {
			f.Brand = brand.Slug
			phrase = withoutPhrase(phrase, brand.Name)
		}
	}
	if reading.taxonomy && f.Category == "" && phrase != "" && !catalog.IsProductTerm(phrase) {
		categories := catalog.ActiveCategories
		cat, err := matchingTaxonomy(ctx, categories, catalog.CategoryName(locale), phrase)
		if err != nil {
			return f, err
		}
		if cat.Slug != "" && !catalog.IsProductTerm(cat.Name) && len(alternatives(cat.Name)) == 0 {
			branch, err := catalog.CategoryBranch(ctx, cat.Slug)
			if err != nil {
				return f, err
			}
			visible, err := catalog.ProductsInCategories(catalog.PublicProducts, branch).Exists(ctx)
			if err != nil {
				return f, err
			}
			if visible {
				f.Category = cat.Slug
				phrase = withoutPhrase(phrase, cat.Name)
			}
		}
	}
	phrase = units.ReplaceAllString(phrase, "${1}${2}")
	phrase = dimensions.ReplaceAllStringFunc(phrase, func(size string) string {
		return strings.Join(strings.Fields(strings.ReplaceAll(size, "×", "x")), "")
	})
	for _, word := range []string{"in stock", "disponibili", "disponibile", "available", "pronta consegna"} {
		if after := withoutPhrase(phrase, word); reading.variant && after != phrase {
			phrase = after
			f.Available = true
		}
	}
	words := strings.Fields(phrase)
	remaining := make([]string, 0, len(words))
	for i := 0; i < len(words); i++ {
		word := words[i]
		if color := catalog.ColorTerm(word); reading.color && color != "" && f.Color == "" {
			f.Color = color
			continue
		}
		if reading.variant && f.Size == "" {
			if (word == "taglia" || word == "size" || word == "tg") && i+1 < len(words) && sizeTerm.MatchString(words[i+1]) {
				i++
				f.Size = strings.ToUpper(words[i])
				continue
			}
			// A single letter after a number is a unit, not a size.
			quantity := len(word) == 1 && i > 0 && !strings.ContainsFunc(words[i-1], func(r rune) bool { return !unicode.IsDigit(r) })
			if !quantity && (len(words) > 1 || f.Brand != "" || f.Category != "" || f.Available) && sizeTerm.MatchString(word) && strings.ContainsFunc(word, unicode.IsLetter) {
				f.Size = strings.ToUpper(word)
				continue
			}
		}
		remaining = append(remaining, word)
	}
	text := strings.Join(remaining, " ")
	if text != catalog.SearchPhrase(original) {
		f.Search = text
	}
	if catalog.IsProductTerm(text) {
		f.Product = true
		return f, nil
	}
	multiple := len(remaining) > 1 && len(remaining) <= 12 && !strings.ContainsAny(text, "%_![]+")
	if multiple || measure.MatchString(text) || dimensionTerm.MatchString(text) {
		f.Words = true
	} else if group := alternatives(text); len(group) > 0 && slices.Contains(group, text) && group[0] != "t-shirt" {
		f.Words = true
	}
	return f, nil
}
