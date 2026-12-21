package koalaimport

import (
	"slices"
	"testing"

	"app/support/catalog"
	"app/support/koalasource"
)

func TestKoalaColorLookKeepsValidHexCodes(t *testing.T) {
	for raw, want := range map[string][]string{
		`["#008041"]`:            {"#008041"},
		`["#FDFCFC","#253274"]`:  {"#fdfcfc", "#253274"},
		`["#333"]`:               {"#333333"},
		`[" #002a5c"]`:           {"#002a5c"},
		`["#AF5B5F;","#000000"]`: {"#af5b5f", "#000000"},
		`["multicolor.jpg"]`:     {},
		`["#FF44611"]`:           {},
		`[]`:                     {},
		``:                       nil,
		`["#111111","#222222","#333333","#444444"]`: {"#111111", "#222222", "#333333"},
	} {
		if got := colorLook(raw); !slices.Equal(got, want) {
			t.Errorf("colorLook(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestKoalaBrandColorsSkipUnusableRows(t *testing.T) {
	colors := brandColors([]koalasource.BrandColor{
		{BrandID: 1, Name: "bianco-blu cina", Code: "bianco-blu cina", Hex: `["#fdfcfc","#253274"]`},
		{BrandID: 1, Name: "leopardato", Hex: `["leopardato.jpg"]`},
		{BrandID: 92, Name: "Heather &amp; Navy", Code: "475", Hex: `["#ABC"]`},
		{BrandID: 92, Name: " ", Hex: `["#000000"]`},
	})
	want := map[int64][]catalog.BrandColor{
		1:  {{Name: "bianco-blu cina", Code: "bianco-blu cina", HexCodes: []string{"#fdfcfc", "#253274"}}},
		92: {{Name: "Heather & Navy", Code: "475", HexCodes: []string{"#aabbcc"}}},
	}
	if len(colors) != len(want) {
		t.Fatalf("unexpected brands: %+v", colors)
	}
	for brand, list := range want {
		if !slices.EqualFunc(colors[brand], list, func(a, b catalog.BrandColor) bool {
			return a.Name == b.Name && a.Code == b.Code && slices.Equal(a.HexCodes, b.HexCodes)
		}) {
			t.Errorf("brand %d: got %+v, want %+v", brand, colors[brand], list)
		}
	}
	if !generalBrand(" generico ") || generalBrand("Gildan") {
		t.Error("the general palette must come only from the Generico manufacturer")
	}
}

func TestProductPaletteKeepsUsedGeneralAndBrandColorsSeparate(t *testing.T) {
	rows := []koalasource.BrandColor{
		{BrandID: 1, Name: "Black", Hex: `["#000"]`},
		{BrandID: 1, Name: "Aqua", Hex: `["#123"]`},
		{BrandID: 31, Name: "aqua", Hex: `["#456"]`},
		{BrandID: 1, Name: "Unused", Hex: `["#789"]`},
		{BrandID: 32, Name: "Black", Hex: `["#333"]`},
	}
	names := map[string]bool{"aqua": true, "black": true}
	p := selectProductPalette(rows, 31, 1, names)
	if len(p.general) != 2 || p.general[0].Name != "Black" || p.general[1].HexCodes[0] != "#112233" || len(p.brand) != 1 || p.brand[0].HexCodes[0] != "#445566" {
		t.Fatalf("palette: %+v", p)
	}
	p = selectProductPalette(rows, 1, 1, names)
	if len(p.general) != 2 || len(p.brand) != 0 {
		t.Fatalf("generico: %+v", p)
	}
}

func TestProductPaletteWithoutGenericManufacturerIgnoresUnassignedRows(t *testing.T) {
	rows := []koalasource.BrandColor{
		{BrandID: 0, Name: "Black", Hex: `["#000"]`},
		{BrandID: 31, Name: "Black", Hex: `["#222"]`},
	}
	p := selectProductPalette(rows, 31, 0, map[string]bool{"black": true})
	if len(p.general) != 0 || len(p.brand) != 1 || p.brand[0].HexCodes[0] != "#222222" {
		t.Fatalf("palette: %+v", p)
	}
}
