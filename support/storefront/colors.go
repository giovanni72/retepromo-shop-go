package storefront

import (
	"context"

	"go.laravel.com/db"

	"app/support/catalog"
	"app/support/media"
	"app/support/shoplocale"
)

// CardColorLimit caps the swatches a card carries; the page shows fewer and sums up the rest as "+N".
const CardColorLimit = 24

type CardColor struct {
	ValueID  int64               `json:"value_id" db:"value_id"`
	Position int                 `json:"position"`
	Name     string              `json:"name"`
	NameEN   string              `json:"name_en" db:"name_en"`
	Swatch   *catalog.Swatch     `json:"swatch" db:"-"`
	Image    string              `json:"image"`
	Photo    *media.Presentation `json:"photo,omitempty" db:"-"`

	ProductID int64             `json:"-" db:"product_id"`
	Code      *string           `json:"-" db:"code"`
	HexCodes  db.JSON[[]string] `json:"-" db:"hex_codes"`
	Look      *string           `json:"-" db:"look"`
}

// The palette tracks active colours, but stock changes independently. Match the
// colour at its option position on a single variant meeting the order minimum.
func productColors(availableOnly bool, sizeParameter string) string {
	if !availableOnly && sizeParameter == "" {
		return "catalog_product_colors"
	}
	joins, conditions := "", ""
	if sizeParameter != "" {
		joins = sizeJoins
		conditions = sizeCondition + sizeParameter + ")"
	}
	if availableOnly {
		conditions += " AND " + catalog.VariantAvailable
	}
	return `(SELECT pc.* FROM catalog_product_colors pc
		JOIN catalog_products ON catalog_products.id = pc.product_id
		WHERE EXISTS (
			SELECT 1 FROM catalog_variants v` + joins + `
			WHERE v.product_id = pc.product_id AND v.active
			  AND (v.value_ids ->> (pc.position - 1))::bigint = pc.value_id` + conditions + `
		))`
}

func (f CatalogFilters) palettes() (string, []any) {
	if f.Size != "" {
		return productColors(f.Available, "?"), []any{f.Size}
	}
	return productColors(f.Available, ""), nil
}

// cardColors reads each product's first colour option from catalog_product_colors, which already
// holds the first variant photo of every colour and the winning swatch, brand first.
func cardColors(ctx context.Context, products []int64, filters CatalogFilters) (map[int64][]CardColor, error) {
	source, args := filters.palettes()
	rows, err := db.Select[CardColor](ctx, `SELECT pc.product_id, pc.position, pc.value_id, pc.image, `+shoplocale.Column("ov", "name", "ov.name", shoplocale.Current(ctx))+` AS name, ov.name_en,
			c.code, COALESCE(c.hex_codes, '[]'::jsonb) AS hex_codes, `+catalog.SwatchImage+` AS look
		FROM (SELECT *,min(position) OVER (PARTITION BY product_id) AS first_position
            FROM `+source+` colors WHERE product_id=ANY(?::bigint[])) pc
		JOIN catalog_option_values ov ON ov.id = pc.value_id
		LEFT JOIN catalog_brand_colors c ON c.id = pc.color_id
		WHERE pc.position=pc.first_position
		ORDER BY pc.product_id, ov.sort_order, lower(ov.name), ov.id`, append(args, products)...)
	if err != nil {
		return nil, err
	}
	colors := map[int64][]CardColor{}
	for _, row := range rows {
		if row.Code != nil {
			row.Swatch = &catalog.Swatch{Code: *row.Code, HexCodes: row.HexCodes.V, Image: *row.Look}
		}
		colors[row.ProductID] = append(colors[row.ProductID], row)
	}
	return colors, nil
}

// CardSizes lists the values of a product's first option that is not a colour, usually sizes.
type CardSizes struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

func cardSizes(ctx context.Context, products []int64) (map[int64]*CardSizes, error) {
	english := shoplocale.Current(ctx) == "en"
	rows, err := db.Select[struct {
		ProductID int64  `db:"product_id"`
		Option    string `db:"option"`
		Value     string `db:"value"`
	}](ctx, `WITH first_options AS (
            SELECT DISTINCT ON (po.product_id) po.product_id, po.position, `+shoplocale.Column("o", "name", "o.name", shoplocale.Current(ctx))+` AS name, o.name_en
            FROM catalog_product_options po JOIN catalog_options o ON o.id=po.option_id
            WHERE po.product_id=ANY(?::bigint[]) AND o.kind <> ?
            ORDER BY po.product_id,po.position
        ), sizes AS (
            SELECT DISTINCT cv.product_id, (cv.value_ids ->> (o.position - 1))::bigint AS value_id
            FROM first_options o JOIN catalog_variants cv ON cv.product_id=o.product_id
            WHERE cv.active AND cv.product_id=ANY(?::bigint[])
        )
        SELECT o.product_id,
			CASE WHEN ? AND o.name_en <> '' THEN o.name_en ELSE o.name END AS option,
			CASE WHEN ? AND ov.name_en <> '' THEN ov.name_en ELSE `+shoplocale.Column("ov", "name", "ov.name", shoplocale.Current(ctx))+` END AS value
		FROM first_options o
        JOIN sizes ON sizes.product_id=o.product_id JOIN catalog_option_values ov ON ov.id=sizes.value_id
        ORDER BY o.product_id, ov.sort_order, lower(ov.name), ov.id`,
		products, catalog.OptionColor, products, english, english)
	if err != nil {
		return nil, err
	}
	sizes := map[int64]*CardSizes{}
	for _, row := range rows {
		if sizes[row.ProductID] == nil {
			sizes[row.ProductID] = &CardSizes{Name: row.Option}
		}
		sizes[row.ProductID].Values = append(sizes[row.ProductID].Values, row.Value)
	}
	return sizes, nil
}
