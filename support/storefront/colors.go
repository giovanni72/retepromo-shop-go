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

// cardColors reads the values of each product's first colour option that an active variant
// uses, with the first variant photo of that colour and the brand swatch, else the general one.
func cardColors(ctx context.Context, products []int64) (map[int64][]CardColor, error) {
	rows, err := db.Select[CardColor](ctx, `WITH choices AS (
			SELECT cv.product_id, po.position, (cv.value_ids ->> (po.position - 1))::bigint AS value_id, cv.sku,
				COALESCE('/catalog-media/' || cv.media_id || '/original', cv.image_key, '') AS image
			FROM catalog_variants cv
			JOIN catalog_product_options po ON po.product_id = cv.product_id
			JOIN catalog_options o ON o.id = po.option_id AND o.kind = ?
			WHERE cv.active AND cv.product_id = ANY(?::bigint[])
				AND po.position = (SELECT min(first.position) FROM catalog_product_options first
					JOIN catalog_options fo ON fo.id = first.option_id AND fo.kind = ? WHERE first.product_id = cv.product_id)
		), used AS (
			SELECT DISTINCT ON (product_id, value_id) product_id, position, value_id, image FROM choices
			ORDER BY product_id, value_id, image = '', sku
		)
		SELECT u.product_id, u.position, u.value_id, u.image, ov.name, ov.name_en, s.code, COALESCE(s.hex_codes, '[]'::jsonb) AS hex_codes, s.look
		FROM used u
		JOIN catalog_option_values ov ON ov.id = u.value_id
		JOIN catalog_products p ON p.id = u.product_id
		LEFT JOIN LATERAL (SELECT c.code, c.hex_codes, COALESCE(c.image_key, '') AS look FROM catalog_brand_colors c
			WHERE c.active AND c.value_id = u.value_id AND (c.brand_id IS NULL OR c.brand_id = p.brand_id)
			ORDER BY c.brand_id NULLS LAST LIMIT 1) s ON true
		ORDER BY u.product_id, ov.sort_order, lower(ov.name), ov.id`,
		catalog.OptionColor, products, catalog.OptionColor)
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
