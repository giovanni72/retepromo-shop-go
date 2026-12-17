package products

import (
	"maps"
	"slices"

	"app/support/cart"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/fiscal"
)

// A markup at the first purchasable quantity also applies before a colour is selected.
// Keep the raw prices private for the configurator and calculate the public fallback here.
func (p *product) applyMarkup(variants []variant, group customergroups.Group, promo catalog.Promotion, tariff fiscal.Tariff, existing int64, limits map[int64]int) error {
	first := catalog.FirstQuantity(p.MinimumQuantity, p.Packs)
	tier := group.TierFor(existing + int64(first))
	if tier.BasisPoints >= 0 {
		return nil
	}
	adjusted := func(base, id int64, t customergroups.Tier) (fiscal.Totals, bool) {
		unit, ok := promo.Unit(base, id, t)
		if !ok {
			return fiscal.Totals{}, false
		}
		return tariff.CheckedLine(unit, 1)
	}
	if len(variants) == 0 {
		total, ok := adjusted(p.PriceCents, 0, tier)
		if !ok {
			return catalog.Invalid("quantity", "Il totale della riga supera il limite supportato.")
		}
		p.Totals, p.Original = total, 0
		return nil
	}
	p.Original = 0
	capacities := slices.Sorted(maps.Values(limits))
	slices.Reverse(capacities)
	var found bool
	for i := range variants {
		v := &variants[i]
		total, ok := adjusted(v.PriceCents, v.ID, tier)
		if !ok {
			return catalog.Invalid("quantity", "Il totale della riga supera il limite supportato.")
		}
		v.Totals, v.Original = total, 0
		if !found && (i == 0 || total.Gross < p.Totals.Gross) {
			p.Totals = total
		}
		limit := catalog.MaxQuantity
		if p.ManageStock {
			limit = limits[v.ID]
		}
		if limit < first {
			continue
		}
		if !found || total.Gross < p.Totals.Gross || total.Gross == p.Totals.Gross && first < p.FromQuantity {
			p.Totals = total
			p.FromQuantity = first
		}
		found = true
		for _, step := range group.Tiers {
			if step.MinimumQuantity <= existing+int64(first) {
				continue
			}
			qty := catalog.FirstQuantity(int(step.MinimumQuantity-existing), p.Packs)
			qty = combinedQuantity(qty, first, limit, capacities)
			if qty == 0 {
				continue
			}
			candidate, valid := adjusted(v.PriceCents, v.ID, group.TierFor(existing+int64(qty)))
			if valid && (candidate.Gross < p.Totals.Gross || candidate.Gross == p.Totals.Gross && qty < p.FromQuantity) {
				p.Totals = candidate
				p.FromQuantity = qty
			}
		}
	}
	return nil
}

// Include the priced variant and use the largest remaining stocks first
// to minimise the number of per-variant minimums needed for this tier.
func combinedQuantity(want, first, own int, capacities []int) int {
	if want <= own {
		return want
	}
	total, count := own, 1
	skippedOwn := false
	for _, capacity := range capacities {
		if !skippedOwn && capacity == own {
			skippedOwn = true
			continue
		}
		if capacity < first || count >= cart.ItemLimit {
			break
		}
		total += capacity
		count++
		if total >= want {
			return max(want, first*count)
		}
	}
	return 0
}
