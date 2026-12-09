package koalaimport

import (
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
