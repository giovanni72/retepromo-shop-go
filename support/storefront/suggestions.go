package storefront

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/customergroups"
	"app/support/media"
	"app/support/shoplocale"
)

type SuggestedCategory struct {
	Name  string `json:"name"`
	Slug  string `json:"slug"`
	Total int    `json:"total"`
	Query string `json:"query"`
}

type SuggestedColor struct {
	ValueID int64           `json:"value_id"`
	Name    string          `json:"name"`
	Swatch  *catalog.Swatch `json:"swatch"`
}

type SuggestedProduct struct {
	Name       string              `json:"name"`
	Model      string              `json:"model"`
	Slug       string              `json:"slug"`
	Image      string              `json:"image"`
	Photo      *media.Presentation `json:"photo"`
	Configured bool                `json:"configured"`
	NetCents   int64               `json:"net_cents"`
	PriceCents int64               `json:"price_cents"`
	Tiers      []CardTier          `json:"tiers"`
	Colors     []SuggestedColor    `json:"colors,omitempty"`
	ColorCount int                 `json:"color_count,omitempty"`
}

type SearchPanel struct {
	Products   []SuggestedProduct  `json:"products"`
	Total      int                 `json:"total"`
	Categories []SuggestedCategory `json:"categories"`
	Phrases    []string            `json:"phrases"`
	Correction string              `json:"correction"`
}

func Suggestions(ctx context.Context, term string, detailed bool, tiers []customergroups.Tier) (SearchPanel, error) {
	result := SearchPanel{Products: []SuggestedProduct{}}
	f, err := ResolveHeaderSearch(ctx, CatalogFilters{Search: term}, false)
	if err != nil {
		return result, err
	}
	scope, err := searchScope(ctx, f)
	if err != nil {
		return result, err
	}
	matches := searchProducts(ctx, scope, f)
	var query *db.Query
	if detailed {
		ids, err := result.selectMatches(ctx, matches, f, term)
		if err != nil || len(ids) == 0 {
			return result, err
		}
		query = Cards(ctx, catalog.PublicProducts.WhereIn("id", ids)).OrderByRaw("array_position(?::bigint[], catalog_products.id)", ids)
	} else {
		query = orderedCards(ctx, matches, f).Limit(5)
	}
	cards, err := query.Get[Card](ctx)
	if err != nil {
		return result, err
	}
	if err = prepareCards(ctx, cards, "", tiers, f); err != nil {
		return result, err
	}
	for _, card := range cards {
		item := SuggestedProduct{Name: card.Name, Model: card.Model, Slug: card.Slug, Image: card.Image, Photo: card.Photo, Configured: card.Configured, NetCents: card.NetCents, PriceCents: card.PriceCents, Tiers: card.Tiers}
		if detailed {
			item.ColorCount = card.ColorCount
			for _, color := range card.Colors[:min(5, len(card.Colors))] {
				item.Colors = append(item.Colors, SuggestedColor{ValueID: color.ValueID, Name: color.Name, Swatch: color.Swatch})
			}
		}
		result.Products = append(result.Products, item)
	}
	return result, nil
}

// One candidate set serves counts, categories, phrases and the five visible cards.
func (p *SearchPanel) selectMatches(ctx context.Context, matches *db.Query, f CatalogFilters, term string) ([]int64, error) {
	locale := shoplocale.Current(ctx)
	sql, args, err := rankedCandidates(matches, f, locale).ToSQL(ctx)
	if err != nil {
		return nil, err
	}
	// A category link lists its entire branch. UNION counts products assigned
	// to both a parent and a child once, just as on the destination page.
	categoryFilter := ""
	if f.Category != "" {
		args = append(args, f.Category)
		categoryFilter = " AND slug=$" + strconv.Itoa(len(args))
	}
	selection, err := db.SelectOne[struct {
		Total      int
		IDs        db.JSON[[]int64] `db:"ids"`
		Categories db.JSON[[]SuggestedCategory]
		Phrases    db.JSON[[]string]
	}](ctx, `
 WITH RECURSIVE matches AS MATERIALIZED (`+sql+`), assigned(category_id,product_id) AS (
 SELECT pc.category_id,pc.product_id FROM catalog_product_categories pc JOIN matches m ON m.id=pc.product_id
 JOIN catalog_categories c ON c.id=pc.category_id WHERE c.active
 UNION
 SELECT c.parent_id,a.product_id FROM assigned a JOIN catalog_categories c ON c.id=a.category_id WHERE c.parent_id IS NOT NULL
 ), groups AS (
 SELECT category_id,count(*) AS total FROM assigned GROUP BY category_id
 ), choices AS (
 SELECT `+catalog.CategoryName(locale)+` AS name,slug,total FROM catalog_categories JOIN groups ON category_id=catalog_categories.id
 WHERE active`+categoryFilter+` ORDER BY total DESC,name,slug LIMIT 3
 ), examples AS (
 SELECT title,priority FROM matches ORDER BY priority,sort_order,title,id LIMIT 500
 ), phrases AS (
 SELECT trim(regexp_replace(array_to_string((string_to_array(title,' '))[1:3],' '),'[[:space:]]+([0-9]+|[-–—])$','')) AS phrase
 FROM examples GROUP BY phrase HAVING count(*)>1
 ORDER BY count(*) DESC,min(priority),phrase LIMIT 4
 )
 SELECT (SELECT count(*) FROM matches) AS total,
 to_json(ARRAY(SELECT id FROM matches ORDER BY priority,sort_order,title,id LIMIT 5)) AS ids,
 to_json(ARRAY(SELECT phrase FROM phrases)) AS phrases,
 COALESCE(json_agg(choices),'[]') AS categories FROM choices`, args...)
	if err != nil {
		return nil, err
	}
	p.Total, p.Phrases, p.Categories = selection.Total, selection.Phrases.V, selection.Categories.V
	p.Phrases = slices.DeleteFunc(p.Phrases, func(s string) bool { return len(s) < 3 || len(s) > 80 || strings.EqualFold(s, term) })
	p.Phrases = p.Phrases[:min(3, len(p.Phrases))]
	if p.Total == 0 {
		if words := strings.Fields(term); len(words) > 1 {
			for _, word := range words {
				if len(word) >= 3 && len(alternatives(word)) > 0 {
					p.Phrases = append(p.Phrases, word)
					break
				}
			}
		}
		return nil, nil
	}
	if f.Search != "" && !strings.EqualFold(f.Search, term) && f.Size == "" && f.Color == "" && !f.Available && f.Brand == "" && f.Category == "" {
		p.Correction = f.Search
	}
	if params := f.Query(Category).Encode(); params != "" {
		for i := range p.Categories {
			p.Categories[i].Query = "?" + params
		}
	}
	return selection.IDs.V, nil
}
