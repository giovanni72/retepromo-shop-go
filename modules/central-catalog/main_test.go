package main

import (
	"app/internal/shopmodules"
	"testing"
)

func TestMarkup(t *testing.T) {
	amounts, err := prices(shopmodules.Pricing{Cents: []int64{105, 999}, Markup: 10})
	if err != nil || amounts[0] != 116 || amounts[1] != 1099 {
		t.Fatal(amounts, err)
	}
	for _, input := range []shopmodules.Pricing{{Markup: -101, Cents: []int64{1}}, {Markup: 10, Cents: []int64{999999999999}}, {Markup: 1001, Cents: []int64{1}}} {
		if _, err = prices(input); err == nil {
			t.Fatal(input)
		}
	}
}

func TestDiscount(t *testing.T) {
	amounts, err := prices(shopmodules.Pricing{Cents: []int64{105, 1434, 0}, Markup: -10})
	if err != nil || amounts[0] != 95 || amounts[1] != 1291 || amounts[2] != 0 {
		t.Fatal(amounts, err)
	}
	amounts, err = prices(shopmodules.Pricing{Cents: []int64{1434}, Markup: -100})
	if err != nil || amounts[0] != 0 {
		t.Fatal(amounts, err)
	}
}
