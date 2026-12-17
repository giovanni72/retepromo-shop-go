package fiscal

import (
	"math"
	"testing"
)

func TestCheckedLineUsesActualTaxAndQuantity(t *testing.T) {
	tariff := Tariff{PriceMode: Exclusive, BasisPoints: 2200}
	if _, ok := tariff.CheckedLine(math.MaxInt64/2, 2); ok {
		t.Fatal("accepted overflowing gross")
	}
	tariff.PriceMode = Inclusive
	if totals, ok := tariff.CheckedLine(math.MaxInt64/2, 2); !ok || totals.Gross != math.MaxInt64-1 {
		t.Fatal(totals, ok)
	}
	if _, ok := tariff.CheckedLine(math.MaxInt64/2, 3); ok {
		t.Fatal("accepted overflowing quantity")
	}
}
