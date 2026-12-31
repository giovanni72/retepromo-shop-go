package catalog

import (
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"
)

// A supplier may prefix every title in a category with the same heading.
// Look at what is being sold, not every item mentioned in the description.
type productKind struct {
	names   []string
	exclude string
}

const drinkAccessory = `lanyard|porta[ -]?(bicchier[ei]|borracc(ia|e)|bottigli[ae])|tapp[oi] di ricambio|(custodi[ae]|astucc(io|i)|scatol[ae]) (per )?(borracc(ia|e)|bottigli[ae]|tazz[ae])|(cup|bottle|mug) (holder|case|box|sleeve)s?|replacement (lid|cap)s?|apribottiglie|bottle opener`

var productKinds = []productKind{
	{[]string{"borracce", "borraccia", "bottles", "bottle"}, drinkAccessory},
	{[]string{"tazze", "tazza", "mugs", "mug"}, drinkAccessory},
	{[]string{"penne", "penna", "pens", "pen"}, `porta[ -]?penn[ae]|p/penn[ae]|astucc(io|i)|ricambi[oi]|refill|pen (holder|case|box)s?|set per colorare|pen drive|notes|notebooks?`},
	{[]string{"zaini", "zaino", "backpacks", "backpack"}, `marsupi[oi]|bors(a|e|one|oni|ello|elli)|trolley|tracoll[ae]|custodi[ae]|coprizain[oi]|backpack (cover|raincover)s?`},
	{[]string{"portabicchiere", "portabicchieri", "porta bicchiere", "porta bicchieri", "cup holder", "cup holders"}, ""},
	{[]string{"portapenne", "portapenna", "porta penne", "porta penna", "pen holder", "pen holders"}, ""},
	{[]string{"astuccio per tazza", "astuccio per tazze", "astucci per tazze", "astucci per tazza", "mug box", "mug boxes"}, ""},
}

func productKindFor(term string) *productKind {
	term = strings.ToLower(term)
	for i := range productKinds {
		if slices.Contains(productKinds[i].names, term) {
			return &productKinds[i]
		}
	}
	return nil
}

// Match whole nouns only. An explicit accessory takes precedence over the
// product it fits, while "borraccia con portabicchiere" asks for the bottle.
func requestedProduct(query string) string {
	words := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, word := range words {
		for n := min(3, len(words)-i); n > 0; n-- {
			term := strings.Join(words[i:i+n], " ")
			if productKindFor(term) != nil {
				return term
			}
		}
		switch word {
		case "porta", "custodia", "custodie", "accessori", "accessorio", "astuccio", "astucci", "tappo", "tappi", "ricambi", "scatola", "scatole", "refill", "case", "cover", "holder":
			return ""
		}
	}
	return ""
}

func IsProductTerm(term string) bool { return productKindFor(term) != nil }

// Only replace a category inferred by the interpreter when it names the
// product itself. More specific categories and manual selections stay scoped.
func ResolveProductSearch(query, term, category string) (string, string) {
	requested := requestedProduct(query)
	kind := productKindFor(requested)
	if kind == nil {
		return term, category
	}
	if term != "" && productKindFor(term) != kind && kind.exclude != "" {
		return term, category
	}
	if other := productKindFor(category); other == kind || other != nil && kind.exclude == "" {
		category = ""
	}
	return requested, category
}

// ProductMatches narrows a header search before counts, facets and pagination.
// Model and variant references remain addressable even when they are nouns.
func ProductMatches(q *db.Query, term, name, description string) *db.Query {
	k := productKindFor(term)
	if k == nil {
		return q
	}
	words := `(` + strings.Join(k.names, "|") + `)([^[:alnum:]]|$)`
	const itemStart = `(^|[[:space:]]+[-–—][[:space:]]+)[[:space:]]*`
	lead := `^[[:space:]]*` + words
	// A bottle supplied with a holder is not a standalone holder.
	condition := description + ` ~* ? OR ` + name + ` ~* ?`
	args := []any{term, term, lead, itemStart + words}
	if k.exclude != "" {
		// A specific description can identify the product even under a
		// broader heading (e.g. a thermal backpack filed under bags).
		exclude := `(` + k.exclude + `)([^[:alnum:]]|$)`
		condition = `(` + description + ` ~* ? OR (` + name + ` ~* ? AND ` + name + ` !~* ?)) AND ` + description + ` !~* ?`
		args = []any{term, term, lead, `(^|[^[:alnum:]])` + words, itemStart + exclude, `^[[:space:]]*` + exclude}
	}
	return q.WhereRaw(`(lower(model)=lower(?) OR catalog_products.id IN (
        SELECT product_id FROM catalog_variants WHERE active AND lower(sku)=lower(?)
	) OR (`+condition+`))`, args...)
}

func ColorTerm(word string) string {
	switch word {
	case "bianca", "bianche", "bianchi", "bianco", "white":
		return "white"
	case "nero", "neri", "nere", "nera", "black":
		return "black"
	case "grigio", "grigia", "grigie", "grigi", "grey", "gray":
		return "grey"
	case "beige":
		return "beige"
	case "marrone", "marroni", "brown":
		return "brown"
	case "rosso", "rossa", "rosse", "rossi", "red":
		return "red"
	case "rosa", "pink":
		return "pink"
	case "arancione", "arancioni", "orange":
		return "orange"
	case "giallo", "gialli", "gialle", "gialla", "yellow":
		return "yellow"
	case "verde", "verdi", "green":
		return "green"
	case "azzurro", "azzurri", "azzurra", "azzurre", "celeste", "celesti":
		return "light-blue"
	case "blu", "blue":
		return "blue"
	case "viola", "purple":
		return "purple"
	case "multicolore", "multicolori":
		return "multi"
	}
	return ""
}
