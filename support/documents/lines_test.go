package documents

import (
	"testing"

	"app/internal/shopdoc"
	"app/support/cart"
	"app/support/fiscal"
)

func TestCommercialAmounts(t *testing.T) {
	// F0.6: EUR 90 of goods after promotion, EUR 20 printing, EUR 10 setup.
	for _, tc := range []struct {
		name                              string
		coupon, shipping, net, tax, gross int64
	}{
		{"preventivo", 0, 0, 12000, 2640, 14640},
		{"carrello", 500, 0, 11500, 2530, 14030},
		{"ordine", 500, 610, 12000, 2640, 14640},
	} {
		t.Run(tc.name, func(t *testing.T) {
			total := cart.Totals{Net: tc.net, Tax: tc.tax, Gross: tc.gross}
			line := cart.Line{Item: cart.Item{Name: "Tazza È", Code: "T01", Quantity: 10}, BasisPoints: 2200, UnitCents: 900, PriceMode: fiscal.Exclusive, Discount: tc.coupon, Prints: []cart.PrintLine{{Position: "Fronte", Technique: "Serigrafia", Gross: 3660, SetupGross: new(int64(1220))}}, Totals: &cart.Totals{Gross: tc.gross - tc.shipping}}
			d := Lines(t.Context(), tc.name, "EUR", []cart.Line{line}, total)
			if len(d.Rows) != 3 || d.Rows[0].Gross != tc.gross-tc.shipping-3660 || d.Rows[1].Gross != 2440 || d.Rows[2].Gross != 1220 {
				t.Fatal(d.Rows)
			}
			if tc.shipping > 0 {
				d.Rows = append(d.Rows, shopdoc.Row{Name: "Spedizione", Gross: tc.shipping})
			}
			if _, err := d.PDF(); err != nil {
				t.Fatal(err)
			}
			line.Prints[0].SetupGross = nil
			old := Lines(t.Context(), tc.name, "EUR", []cart.Line{line}, total)
			if len(old.Rows) != 2 || old.Rows[1].Gross != 3660 {
				t.Fatal("historical print total")
			}
		})
	}
}
