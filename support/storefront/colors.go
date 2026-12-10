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

// cardColors reads each product's first colour option from catalog_product_colors, which already
// holds the first variant photo of every colour and the winning swatch, brand first.
func cardColors(ctx context.Context, products []int64) (map[int64][]CardColor, error) {
	rows, err := db.Select[CardColor](ctx, `SELECT pc.product_id, pc.position, pc.value_id, pc.image, ov.name, ov.name_en,
			c.code, COALESCE(c.hex_codes, '[]'::jsonb) AS hex_codes, COALESCE(c.image_key, '') AS look
		FROM catalog_product_colors pc
		JOIN catalog_option_values ov ON ov.id = pc.value_id
		LEFT JOIN catalog_brand_colors c ON c.id = pc.color_id
		WHERE pc.product_id = ANY(?::bigint[])
			AND pc.position = (SELECT min(first.position) FROM catalog_product_colors first WHERE first.product_id = pc.product_id)
		ORDER BY pc.product_id, ov.sort_order, lower(ov.name), ov.id`, products)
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
	}](ctx, `SELECT DISTINCT ON (po.product_id, ov.sort_order, lower(ov.name), ov.id) po.product_id,
			CASE WHEN ? AND o.name_en <> '' THEN o.name_en ELSE o.name END AS option,
			CASE WHEN ? AND ov.name_en <> '' THEN ov.name_en ELSE ov.name END AS value
		FROM catalog_product_options po
		JOIN catalog_options o ON o.id = po.option_id AND o.kind <> ?
		JOIN catalog_variants cv ON cv.product_id = po.product_id AND cv.active
		JOIN catalog_option_values ov ON ov.id = (cv.value_ids ->> (po.position - 1))::bigint
		WHERE po.product_id = ANY(?::bigint[])
			AND po.position = (SELECT min(first.position) FROM catalog_product_options first
				JOIN catalog_options fo ON fo.id = first.option_id AND fo.kind <> ? WHERE first.product_id = po.product_id)
		ORDER BY po.product_id, ov.sort_order, lower(ov.name), ov.id`,
		english, english, catalog.OptionColor, products, catalog.OptionColor)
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
