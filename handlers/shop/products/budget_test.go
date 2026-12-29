package products

import (
	"context"
	"testing"

	protocol "app/internal/configprotocol"
	"app/modules/product-configurator/rules"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
)

type testConfigurator struct{}

func (testConfigurator) Evaluate(_ context.Context, request protocol.Request) (protocol.Result, error) {
	return rules.Evaluate(request), nil
}

func TestBudgetMaximumMatchesEveryPack(t *testing.T) {
	// The cheaper SKU runs out, the print price drops at 50, and existing
	// items qualify the next order for a group discount before 100 pieces.
	p := lotPrices{
		first: 12, engine: testConfigurator{}, brief: shoppingBrief{Printed: true, Maximize: true, HasTotal: true},
		variants: []lotVariant{
			{offerVariant{ID: 1, Stock: 68, PriceCents: 100}, 60, 8},
			{offerVariant{ID: 2, Stock: 150, PriceCents: 130}, 150, 0},
		},
		request: protocol.Request{Operation: "quote", Existing: 8, Packs: 6, Minimum: 4, ManageStock: true, Catalog: protocol.Catalog{
			HasOptions: true, HasVariants: true, CodeActive: true, Minimum: 10,
			Tiers: []protocol.Tier{{ID: 1, Minimum: 1, Active: true}, {ID: 2, Minimum: 50, Active: true}},
			Combinations: []protocol.Combination{
				{Active: true, TypeActive: true, PositionActive: true, Offer: protocol.Offer{ID: 1, TypeID: 1, AllowsUpload: true, GuaranteedQuantity: 42, GuaranteedCents: 4300}, Prices: []protocol.Price{{TierID: 1, UnitCents: 114, SetupCents: 1300}, {TierID: 2, UnitCents: 32, SetupCents: 50}}},
				{Active: true, TypeActive: true, PositionActive: true, Offer: protocol.Offer{ID: 2, TypeID: 2, AllowsUpload: true}, Prices: []protocol.Price{{TierID: 1, UnitCents: 138, SetupCents: 900}, {TierID: 2, UnitCents: 88, SetupCents: 30}}},
			},
		}},
	}
	group := customergroups.Group{Tiers: []customergroups.Tier{{MinimumQuantity: 100, BasisPoints: 4500}}}
	for _, mode := range []string{fiscal.Exclusive, fiscal.Inclusive} {
		p.tariff = fiscal.Tariff{PriceMode: mode, BasisPoints: 2200}
		for _, net := range []bool{false, true} {
			p.brief.Net = net
			for _, cap := range []int64{0, 95, 160, 265} {
				p.brief.Unit, p.brief.HasUnit = cap, cap > 0
				for _, limit := range []int64{0, 3000, 6000, 7400, 7900, 8000, 9000, 12500, 15000, 19500, 35000} {
					p.brief.Total = limit
					got, err := p.prices(t.Context(), group, catalog.Promotion{})
					if err != nil {
						t.Fatal(err)
					}
					want := map[int64]int{}
					for n := p.first; n <= 150; n += 6 {
						for _, v := range p.variants {
							r := p.request
							unit, _ := group.TierFor(int64(n) + 8).Unit(v.PriceCents)
							r.Variants = []protocol.Variant{{ID: v.ID, Quantity: n, Stock: v.Stock, InCart: v.inCart, UnitCents: unit}}
							out := rules.Evaluate(r)
							goods := p.tariff.Line(unit, n)
							for _, o := range out.Offers {
								work := p.tariff.Line(o.TotalCents, 1)
								if p.brief.accepts(goods.Net+work.Net, goods.Gross+work.Gross, n) {
									want[o.ID] = n
								}
							}
						}
					}
					if len(got) != len(want) {
						t.Fatalf("%v %v %v %v got %+v want %v", limit, cap, mode, net, got, want)
					}
					for _, e := range got {
						if e.Quantity != want[e.Combination] || e.Example {
							t.Fatalf("%v %v %v %v got %+v want %v", limit, cap, mode, net, got, want)
						}
					}
				}
			}
		}
	}
}
