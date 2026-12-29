package products

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	protocol "app/internal/configprotocol"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/customization"
	"app/support/fiscal"
)

type lotVariant struct {
	offerVariant
	limit, inCart int
}

type lotPrices struct {
	brief    shoppingBrief
	family   string
	first    int
	variants []lotVariant
	request  protocol.Request
	engine   customization.Engine
	tariff   fiscal.Tariff
}

func (p lotPrices) prices(ctx context.Context, group customergroups.Group, promo catalog.Promotion) ([]estimate, error) {
	limit := 0
	for _, v := range p.variants {
		limit = max(limit, v.limit)
	}
	lo, hi := p.first, limit
	if !p.brief.Maximize {
		q := p.brief.Quantity
		if q == 0 {
			q = p.first
			if sample := catalog.FirstQuantity(max(100, q), p.request.Packs); sample <= limit {
				q = sample
			}
		}
		if q < p.first || q > limit || q%p.request.Packs != 0 {
			return nil, nil
		}
		lo, hi = q, q
	}
	best := map[int64]estimate{}
	starts := p.breakpoints(group, lo, hi)
	limitMethods := 1
	if p.brief.Printed {
		types := map[int64]bool{}
		for _, c := range p.request.Catalog.Combinations {
			if c.Active && c.TypeActive && c.PositionActive && !c.Excluded && p.matches(c.Offer) {
				types[c.Offer.TypeID] = true
			}
		}
		limitMethods = min(3, len(types))
	}
	for i := len(starts) - 1; i >= 0 && len(best) < limitMethods; i-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tier := group.TierFor(p.request.Existing + int64(starts[i]))
		p.request.DiscountBP = tier.BasisPoints
		choices := p.choices(tier, promo, starts[i])
		if len(choices) > 0 {
			if err := p.interval(ctx, starts[i], min(hi, choices[len(choices)-1].limit), choices, best); err != nil {
				return nil, err
			}
		}
		hi = starts[i] - p.request.Packs
	}
	options := make([]estimate, 0, len(best))
	for _, e := range best {
		options = append(options, e)
	}
	slices.SortFunc(options, p.compare)
	return options[:min(3, len(options))], nil
}

// A larger pack can cost less at the start of a new merchandise or printing tier.
func (p lotPrices) breakpoints(group customergroups.Group, lo, hi int) []int {
	out := []int{lo}
	add := func(start int) {
		q := catalog.FirstQuantity(start, p.request.Packs)
		if q > lo && q <= hi {
			out = append(out, q)
		}
	}
	for _, t := range group.Tiers {
		if t.MinimumQuantity > p.request.Existing {
			add(int(t.MinimumQuantity - p.request.Existing))
		}
	}
	for _, t := range p.request.Catalog.Tiers {
		if t.Active {
			add(t.Minimum)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Keep the cheapest available SKU at each stock threshold.
func (p lotPrices) choices(tier customergroups.Tier, promo catalog.Promotion, low int) []lotVariant {
	var out []lotVariant
	for _, v := range p.variants {
		unit, ok := promo.Unit(v.PriceCents, v.ID, tier)
		if !ok || unit <= 0 || v.limit < low {
			continue
		}
		v.PriceCents = unit
		out = append(out, v)
	}
	slices.SortStableFunc(out, func(a, b lotVariant) int { return cmp.Compare(a.PriceCents, b.PriceCents) })
	limit := 0
	return slices.DeleteFunc(out, func(v lotVariant) bool {
		if v.limit <= limit {
			return true
		}
		limit = v.limit
		return false
	})
}

func (p lotPrices) compare(a, b estimate) int {
	if a.Quantity != b.Quantity {
		return cmp.Compare(b.Quantity, a.Quantity)
	}
	if p.brief.Net && a.Net != b.Net {
		return cmp.Compare(a.Net, b.Net)
	}
	if a.Gross != b.Gross {
		return cmp.Compare(a.Gross, b.Gross)
	}
	return cmp.Compare(a.Combination, b.Combination)
}

func (p lotPrices) interval(ctx context.Context, lo, hi int, choices []lotVariant, best map[int64]estimate) error {
	// Skip a whole tier if even unprinted goods exceed the overall budget.
	if p.brief.Maximize {
		hi = p.fit(lo, hi, choices, protocol.Offer{}, hi, false)
	}
	for hi >= lo {
		v := choices[slices.IndexFunc(choices, func(v lotVariant) bool { return v.limit >= hi })]
		offers, err := p.quote(ctx, v, hi)
		if err != nil {
			return err
		}
		next := 0
		for _, o := range offers {
			if prev, ok := best[o.TypeID]; ok && prev.Quantity > hi {
				continue
			}
			e, ok := p.total(v, hi, o.TotalCents)
			if ok && p.brief.accepts(e.Net, e.Gross, hi) {
				e.Combination, e.Technique, e.Position, e.TierMinimum = o.ID, o.Technique, o.Position, o.TierMinimum
				if prev, found := best[o.TypeID]; !found || p.compare(e, prev) < 0 {
					best[o.TypeID] = e
				}
			} else if hi > lo {
				next = max(next, p.fit(lo, hi-p.request.Packs, choices, o, hi, true))
			}
		}
		if len(best) >= 3 || !p.brief.Printed && len(best) > 0 {
			break
		}
		hi = next
	}
	return nil
}

// Within one tier the configurator's rate and setup are a lower bound for
// smaller runs. A guaranteed minimum may raise it. Only a fresh quote at the
// candidate quantity can enter the results.
func (p lotPrices) fit(lo, hi int, variants []lotVariant, o protocol.Offer, quoted int, unitLimit bool) int {
	step := p.request.Packs
	for i := len(variants) - 1; i >= 0; i-- {
		v := variants[i]
		start := lo
		if i > 0 {
			start = variants[i-1].limit + step
		}
		end := min(hi, v.limit)
		if start > end {
			continue
		}
		cost := func(q int) int64 {
			printing := o.TotalCents
			if !o.GuaranteedApplied {
				printing -= o.UnitCents * int64(quoted-q)
			}
			e, ok := p.total(v, q, printing)
			if !ok {
				return math.MaxInt64
			}
			if p.brief.Net {
				return e.Net
			}
			return e.Gross
		}
		// Totals increase in this interval. A per-piece ceiling must be
		// checked separately because tax is rounded for two distinct lines.
		left, right := start/step, end/step
		for left <= right {
			mid := (left + right) / 2
			if cost(mid*step) <= p.brief.Total {
				left = mid + 1
			} else {
				right = mid - 1
			}
		}
		last := right * step
		if last < start {
			continue
		}
		if !unitLimit || !p.brief.HasUnit {
			return last
		}
		excess := func(q int) int64 { return cost(q) - p.brief.Unit*int64(q) }
		// Before rounding, excess is linear. Rounding goods and printing can
		// change it by at most one cent at either end or any interior point.
		if excess(start) > 2 && excess(last) > 2 {
			continue
		}
		for q := last; q >= start; q -= step {
			if excess(q) <= 0 {
				return q
			}
		}
	}
	return 0
}

func (p lotPrices) total(v lotVariant, qty int, printing int64) (estimate, bool) {
	goods, ok := p.tariff.CheckedLine(v.PriceCents, qty)
	if !ok {
		return estimate{}, false
	}
	work, ok := p.tariff.CheckedLine(printing, 1)
	if !ok || work.Gross > math.MaxInt64-goods.Gross {
		return estimate{}, false
	}
	return estimate{
		Family: p.family, SKU: v.SKU, VariantID: v.ID, Quantity: qty, Managed: p.request.ManageStock, Image: v.Image,
		Example: p.brief.Quantity == 0 && !p.brief.Maximize,
		Net:     goods.Net + work.Net, Gross: goods.Gross + work.Gross, PrintNet: work.Net, PrintGross: work.Gross,
	}, true
}

func (p lotPrices) quote(ctx context.Context, v lotVariant, qty int) ([]protocol.Offer, error) {
	if !p.brief.Printed {
		return []protocol.Offer{{}}, nil
	}
	request := p.request
	request.Variants = []protocol.Variant{{ID: v.ID, SKU: v.SKU, UnitCents: v.PriceCents, Revision: v.Revision, Quantity: qty, Stock: v.Stock, InCart: v.inCart}}
	output, err := p.engine.Evaluate(ctx, request)
	if err != nil {
		return nil, err
	}
	if output.Issue != nil || len(output.Offers) == 0 {
		return nil, nil
	}
	if len(output.Goods) != 1 || output.Goods[0].VariantID != v.ID || output.Goods[0].UnitCents != v.PriceCents || output.Goods[0].Quantity != qty || output.Quantity != qty || output.MerchandiseQuantity != request.Existing+int64(qty) {
		return nil, errors.New("invalid configurator response")
	}
	output.Offers = slices.DeleteFunc(output.Offers, func(o protocol.Offer) bool {
		return !p.matches(o)
	})
	if err := customization.Translate(ctx, &output); err != nil {
		return nil, err
	}
	return output.Offers, nil
}

func (p lotPrices) matches(o protocol.Offer) bool {
	return o.AllowsUpload && strings.Contains(strings.ToLower(o.Technique), p.brief.Technique) && strings.Contains(strings.ToLower(o.Position), p.brief.Position)
}
