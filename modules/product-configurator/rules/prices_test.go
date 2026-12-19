package rules

import (
	"testing"

	p "app/internal/configprotocol"
)

func TestGuaranteeNeverReducesPrintOrTotal(t *testing.T) {
	c := p.Catalog{HasOptions: true, HasVariants: true, CodeActive: true,
		Tiers: []p.Tier{{ID: 1, Minimum: 1, Active: true}, {ID: 2, Minimum: 10, Active: true}},
		Combinations: []p.Combination{{
			Active: true, TypeActive: true, PositionActive: true, SupportsFormat: true,
			Offer:  p.Offer{GuaranteedQuantity: 20, A3PercentBP: new(int64(1000))},
			Prices: []p.Price{{TierID: 1, UnitCents: 200, SetupCents: 100}, {TierID: 2, UnitCents: 100, SetupCents: 500}},
		}},
	}
	for _, tc := range []struct {
		minimum, print, setup, total, a3 int64
		applied                          bool
	}{
		{500, 1000, 500, 1500, 1650, false},
		{1200, 1000, 500, 1500, 1650, false},
		{1400, 1000, 500, 1500, 1650, false},
		{1600, 1600, 100, 1700, 1870, true},
	} {
		c.Combinations[0].Offer.GuaranteedCents = tc.minimum
		got := offers(c, 10)[0]
		if got.PrintCents != tc.print || got.SetupCents != tc.setup || got.TotalCents != tc.total || *got.A3TotalCents != tc.a3 || got.GuaranteedApplied != tc.applied {
			t.Errorf("minimum %d: unexpected offer %+v", tc.minimum, got)
		}
	}
}
