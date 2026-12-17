package customergroups

import "testing"

func TestMarkupKeepsPrecisionBeforeDivision(t *testing.T) {
	tier := Tier{BasisPoints: -999999999900}
	if got, ok := tier.Unit(20000000000); !ok || got != 2000000019800000000 {
		t.Fatal(got, ok)
	}
	if _, ok := tier.Unit(200000000000); ok {
		t.Fatal("accepted overflowing unit price")
	}
}
