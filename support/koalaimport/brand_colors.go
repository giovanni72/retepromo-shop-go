package koalaimport

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"go.laravel.com/validation"

	"app/support/catalog"
	"app/support/koalasource"
)

var hexCode = regexp.MustCompile(`^#([0-9a-f]{3}|[0-9a-f]{6})$`)

// Koala keeps the general palette under a manufacturer called "Generico", as retepromo-shop2 did.
func generalBrand(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), "Generico")
}

func brandColors(source []koalasource.BrandColor) map[int64][]catalog.BrandColor {
	colors := map[int64][]catalog.BrandColor{}
	for _, row := range source {
		name := plainName(row.Name)
		var invalid validation.Errors
		catalog.CheckText(&invalid, "name", name, 80, true, false)
		hex := colorLook(row.Hex)
		if len(invalid) != 0 || len(hex) == 0 {
			continue
		}
		code := []rune(plainName(row.Code))
		colors[row.BrandID] = append(colors[row.BrandID], catalog.BrandColor{Name: name, Code: string(code[:min(len(code), 40)]), HexCodes: hex})
	}
	return colors
}

// colorLook keeps up to three valid hex codes; Koala also stores texture file names here, which are skipped.
func colorLook(raw string) []string {
	var entries []string
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return nil
	}
	hex := []string{}
	for _, entry := range entries {
		entry = strings.ToLower(strings.TrimRight(strings.TrimSpace(entry), ";"))
		if !hexCode.MatchString(entry) {
			continue
		}
		if len(entry) == 4 {
			entry = string([]byte{'#', entry[1], entry[1], entry[2], entry[2], entry[3], entry[3]})
		}
		if hex = append(hex, entry); len(hex) == 3 {
			break
		}
	}
	return hex
}

type productPalette struct {
	brand, general []catalog.BrandColor
}

func readProductPalette(ctx context.Context, source koalasource.Source, brandID int64, products []koalasource.Product) (productPalette, error) {
	names := map[string]bool{}
	for _, p := range products {
		for _, v := range p.Variants {
			if name := plainName(v.Color); name != "" {
				names[strings.ToLower(name)] = true
			}
		}
	}
	if len(names) == 0 {
		return productPalette{}, nil
	}
	rows, err := source.BrandColors(ctx)
	if err != nil || len(rows) == 0 {
		return productPalette{}, err
	}
	brands, err := source.BrandRows(ctx, false)
	if err != nil {
		return productPalette{}, err
	}
	var generalID int64
	for _, b := range brands {
		if b.ID > 0 && generalBrand(plainName(b.Name)) {
			generalID = b.ID
			break
		}
	}
	return selectProductPalette(rows, brandID, generalID, names), nil
}

func selectProductPalette(rows []koalasource.BrandColor, brandID, generalID int64, names map[string]bool) productPalette {
	var selected []koalasource.BrandColor
	for _, row := range rows {
		if row.BrandID <= 0 || (row.BrandID != brandID && row.BrandID != generalID) {
			continue
		}
		if names[strings.ToLower(plainName(row.Name))] {
			selected = append(selected, row)
		}
	}
	byBrand := brandColors(selected)
	result := productPalette{general: byBrand[generalID]}
	if brandID != generalID {
		result.brand = byBrand[brandID]
	}
	return result
}
