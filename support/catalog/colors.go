package catalog

import (
	"context"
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

// Swatches resolves each value's look for a product's brand, falling back to the general colour.
func Swatches(ctx context.Context, brandID *int64, valueIDs []int64) (map[int64]*Swatch, error) {
	swatches := make(map[int64]*Swatch, len(valueIDs))
	if len(valueIDs) == 0 {
		return swatches, nil
	}
	rows, err := db.Select[struct {
		ValueID  int64             `db:"value_id"`
		Code     string            `db:"code"`
		HexCodes db.JSON[[]string] `db:"hex_codes"`
		Image    string            `db:"image"`
	}](ctx, `SELECT DISTINCT ON (value_id) value_id, code, hex_codes, COALESCE(image_key, '') AS image
		FROM catalog_brand_colors
		WHERE active AND value_id = ANY(?::bigint[]) AND (brand_id IS NULL OR brand_id = ?)
		ORDER BY value_id, brand_id NULLS LAST`, valueIDs, brandID)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		swatches[row.ValueID] = &Swatch{Code: row.Code, HexCodes: row.HexCodes.V, Image: row.Image}
	}
	return swatches, nil
}
