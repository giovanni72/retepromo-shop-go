package koalaimport

import (
	"testing"

	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/koalasource"
)

func TestKoalaPriceRoundsOnceAtCatalogPrecision(t *testing.T) {
	for _, tc := range []struct {
		raw, from, to, want string
		basis               int64
	}{
		{"4.9960", fiscal.Exclusive, fiscal.Inclusive, "7.49", 5000},
		{"0.0050", fiscal.Inclusive, fiscal.Inclusive, "0.01", 2200},
		{"7.5000", fiscal.Inclusive, fiscal.Exclusive, "5.00", 5000},
		{"-1.0000", fiscal.Exclusive, fiscal.Inclusive, "", 2200},
		{"1.23456", fiscal.Exclusive, fiscal.Inclusive, "", 2200},
		{"1.2300", "", fiscal.Inclusive, "", 2200},
	} {
		if got, ok := price(tc.raw, tc.from, tc.to, tc.basis); got != tc.want || ok != (tc.want != "") {
			t.Errorf("price(%q, %q, %q, %d) = %q, %t; want %q", tc.raw, tc.from, tc.to, tc.basis, got, ok, tc.want)
		}
	}
}

func TestKoalaSingleVariantWithoutColorOrSizeKeepsSKU(t *testing.T) {
	row := koalasource.Product{ID: 1, Kind: "configurable", Model: " k-single ", Price: "4.9960",
		Italian: koalasource.Translation{Name: "Giacca"}, Variants: []koalasource.Variant{{SKU: " k-single ", Price: "4.9960", Stock: 4, Active: true}}}
	item := normalize(row, catalogimport.Job{Source: "k:123456789", PriceMode: fiscal.Inclusive, TaxBasisPoints: new(int64(2200))}, Request{
		SourcePriceMode: fiscal.Exclusive,
	})
	product := item.Product
	if item.Problem != "" || len(product.Variants) != 1 || len(product.NamedAxes) != 1 || product.NamedAxes[0] != "Variante" {
		t.Fatalf("importazione singola variante: %+v", item)
	}
	variant := product.Variants[0]
	if product.Model != "K-SINGLE" || variant.SKU != product.Model || variant.Price != "6.10" || variant.Stock != 4 ||
		!variant.Active || len(variant.ValueNames) != 1 || variant.ValueNames[0] != "K-SINGLE" {
		t.Fatalf("variante generata: %+v", variant)
	}
}
