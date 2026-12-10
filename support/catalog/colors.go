package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"go.laravel.com/db"
)

const (
	OptionList  = "list"
	OptionColor = "color"
)

// OptionKind recognises the colour axis by name, as Koala and older catalogues only send a label.
func OptionKind(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "colore", "colori", "color", "colour":
		return OptionColor
	}
	return OptionList
}

type Swatch struct {
	Code     string   `json:"code"`
	HexCodes []string `json:"hex_codes"`
	Image    string   `json:"image"`
}

// SwatchImage is the swatch texture of a catalog_brand_colors row aliased c, as a public URL.
const SwatchImage = "COALESCE('/catalog-media/' || c.media_id || '/thumbnail', c.image_key, '')"

// ProductSwatches reads the swatch each colour of a product shows, as catalog_product_colors
// resolved it: the brand colour first, else the general one.
func ProductSwatches(ctx context.Context, productID int64) (map[int64]*Swatch, error) {
	rows, err := db.Select[struct {
		ValueID  int64             `db:"value_id"`
		Code     string            `db:"code"`
		HexCodes db.JSON[[]string] `db:"hex_codes"`
		Image    string            `db:"image"`
	}](ctx, `SELECT pc.value_id, c.code, c.hex_codes, `+SwatchImage+` AS image
		FROM catalog_product_colors pc JOIN catalog_brand_colors c ON c.id = pc.color_id
		WHERE pc.product_id = ?`, productID)
	if err != nil {
		return nil, err
	}
	swatches := make(map[int64]*Swatch, len(rows))
	for _, row := range rows {
		swatches[row.ValueID] = &Swatch{Code: row.Code, HexCodes: row.HexCodes.V, Image: row.Image}
	}
	return swatches, nil
}

type BrandColor struct {
	Name     string   `json:"name"`
	Code     string   `json:"code"`
	HexCodes []string `json:"hex_codes"`
}

// SaveBrandColors upserts the colours of a brand, or the general colours when brandID is nil, onto
// the values of the colour option, creating the values so products imported later find them.
func SaveBrandColors(ctx context.Context, brandID *int64, colors []BrandColor) (int64, error) {
	if len(colors) == 0 {
		return 0, nil
	}
	option, err := colorOption(ctx)
	if err != nil {
		return 0, err
	}
	// One statement cannot update the same row twice, so the first spelling of a name wins.
	var names, codes, hexes []string
	seen := make(map[string]bool, len(colors))
	for _, color := range colors {
		key := strings.ToLower(color.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		hex, err := json.Marshal(color.HexCodes)
		if err != nil {
			return 0, err
		}
		names, codes, hexes = append(names, color.Name), append(codes, color.Code), append(hexes, string(hex))
	}
	if _, err := db.Exec(ctx, `INSERT INTO catalog_option_values (option_id, name, sort_order)
		SELECT ?, name, 0 FROM unnest(?::text[]) AS name ON CONFLICT DO NOTHING`, option, names); err != nil {
		return 0, err
	}
	target := "(value_id, brand_id) WHERE brand_id IS NOT NULL"
	if brandID == nil {
		target = "(value_id) WHERE brand_id IS NULL"
	}
	// A colour edited in admin is the shop's own from then on, so the import leaves it as it is.
	result, err := db.Exec(ctx, `INSERT INTO catalog_brand_colors (value_id, brand_id, code, hex_codes, imported, created_at, updated_at)
		SELECT v.id, ?::bigint, c.code, c.hex::jsonb, true, now(), now()
		FROM unnest(?::text[], ?::text[], ?::text[]) AS c(name, code, hex)
		JOIN catalog_option_values v ON v.option_id = ? AND lower(v.name) = lower(c.name)
		ON CONFLICT `+target+` DO UPDATE SET code = excluded.code, hex_codes = excluded.hex_codes, updated_at = excluded.updated_at
		WHERE catalog_brand_colors.edited_at IS NULL
			AND (catalog_brand_colors.code, catalog_brand_colors.hex_codes) IS DISTINCT FROM (excluded.code, excluded.hex_codes)`,
		brandID, names, codes, hexes, option)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func colorOption(ctx context.Context) (int64, error) {
	options := db.Table("catalog_options")
	if _, err := options.InsertOrIgnore(ctx, db.Values{"name": "Colore", "kind": OptionColor}); err != nil {
		return 0, err
	}
	return options.WhereRaw("lower(name) = 'colore'").SharedLock().Value[int64](ctx, "id")
}
