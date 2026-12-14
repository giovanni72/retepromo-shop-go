package koalaimport

import (
	k "app/internal/koalaprotocol"
	"strings"

	"go.laravel.com/validation"

	"app/support/catalog"
	"app/support/koalasource"
)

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

func colorLook(raw string) []string { return k.ColorLook(raw) }
