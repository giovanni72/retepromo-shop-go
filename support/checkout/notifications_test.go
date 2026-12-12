package checkout

import (
	"testing"

	"app/support/cart"
)

func TestOrderSummaryKeepsConfigurationsSeparate(t *testing.T) {
	line := cart.Line{
		Item:          cart.Item{ConfigurationID: "one", Name: "Polo", Code: "P-L", Quantity: 2},
		ProductCode:   "P",
		VariantValues: []cart.VariantValue{{Axis: "Taglia", Name: "L"}},
		Prints:        []cart.PrintLine{{Position: "Fronte", Technique: "Serigrafia"}},
		Totals:        &cart.Totals{Gross: 1100},
	}
	second := line
	second.Code, second.Quantity, second.Totals = "P-M", 1, &cart.Totals{Gross: 700}
	second.VariantValues = []cart.VariantValue{{Axis: "Taglia", Name: "M"}}
	neutral := line
	neutral.ConfigurationID, neutral.Prints = "two", nil
	items := orderMailSummary(Snapshot{Lines: []cart.Line{line, neutral, second}}, "it").Items
	if len(items) != 2 || items[0].Quantity != 3 || items[0].GrossCents != 1800 || items[0].Name != "Polo · P · Fronte · Serigrafia" || len(items[0].Variants) != 2 || items[0].Variants[1] != "1 × P-M · Taglia M" || items[1].Name != "Polo · P" {
		t.Fatalf("unexpected order summary: %+v", items)
	}
}

func TestDirectVariantInOrderSummary(t *testing.T) {
	line := cart.Line{
		Item:          cart.Item{Name: "Polo", Code: "P-L", Quantity: 2},
		VariantValues: []cart.VariantValue{{Axis: "Taglia", AxisEN: "Size", Name: "L"}, {Axis: "Colore", AxisEN: "Colour", Name: "Nero", NameEN: "Black"}},
		Totals:        &cart.Totals{Gross: 1600},
	}
	items := orderMailSummary(Snapshot{Lines: []cart.Line{line}}, "en").Items
	if len(items) != 1 || len(items[0].Variants) != 1 || items[0].Variants[0] != "2 × P-L · Size L · Colour Black" {
		t.Fatalf("missing direct variant: %+v", items)
	}
}
