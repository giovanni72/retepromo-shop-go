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
