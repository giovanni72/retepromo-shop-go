package shopmodules

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type SearchInput struct {
	Chat       string   `json:"chat,omitempty"`
	Query      string   `json:"query"`
	Terms      []string `json:"terms"`
	Categories []string `json:"categories"`
	Brands     []string `json:"brands"`
}

type SearchFilters struct {
	Quantity  int    `json:"quantity,omitempty"`
	Compare   int    `json:"compare,omitempty"`
	Size      string `json:"size,omitempty"`
	Term      string `json:"term"`
	Category  string `json:"category"`
	Brand     string `json:"brand"`
	Color     string `json:"color"`
	Available bool   `json:"available"`
	Partial   bool   `json:"partial"`
}

func (s SearchInput) Valid() bool {
	return (s.Chat == "" || s.Chat == "browse" || s.Chat == "selected") && strings.TrimSpace(s.Query) != "" && utf8.RuneCountInString(s.Query) <= 120 && !strings.ContainsFunc(s.Query, unicode.IsControl) && len(s.Terms) <= 100 && len(s.Categories) <= 50 && len(s.Brands) <= 20
}

func (s SearchInput) Accepts(f SearchFilters) bool {
	if f.Quantity < 0 || f.Quantity > 999999 || f.Compare < 0 || f.Compare > 999999 || len(f.Size) > 40 || strings.ContainsFunc(f.Size, unicode.IsControl) {
		return false
	}
	if f.Color != "" && !slices.Contains(strings.Fields("white black grey beige brown red pink orange yellow green light-blue blue purple multi"), f.Color) {
		return false
	}
	return (f.Term == "" || slices.Contains(s.Terms, f.Term)) && (f.Category == "" || slices.Contains(s.Categories, f.Category)) && (f.Brand == "" || slices.Contains(s.Brands, f.Brand)) &&
		(s.Chat != "" || f.Term != "" || f.Category != "" || f.Brand != "" || f.Color != "" || f.Available)
}

var thousands = regexp.MustCompile(`(^|[^\pL\d.,-])([1-9]\d{0,2})([., \x{00a0}\x{202f}])(\d{3})`)
var amountEnd = regexp.MustCompile(`(?i)^(?:$|[\s;!?+]|[.,](?:$|[^\d])|(?:[smlx]+|pz)\b)`)

func GroupedAmounts(q, locale string) string {
	sep := "."
	if locale == "en" {
		sep = ","
	}
	var out strings.Builder
	last := 0
	for _, m := range thousands.FindAllStringSubmatchIndex(q, -1) {
		if s := q[m[6]:m[7]]; (s == sep || strings.TrimSpace(s) == "") && amountEnd.MatchString(q[m[1]:]) {
			out.WriteString(q[last:m[6]])
			last = m[7]
		}
	}
	return out.String() + q[last:]
}
