// Package rules evaluates the shop's immutable catalog snapshot without database access.
package rules

import (
	"fmt"

	p "app/internal/configprotocol"
	"app/modules/product-configurator/mockups"
	"app/support/catalog"
)

func Evaluate(in p.Request) p.Result {
	out := p.Result{Version: p.Version}
	c := in.Catalog
	if c.HasOptions && c.CodeActive {
		out.Minimum = &c.Minimum
	}
	switch in.Operation {
	case "mockup":
		out.Mockup = mockups.Policy()
	case "native":
		if in.Native != nil {
			out.HTML = renderNative(*in.Native)
		}
	case "examples":
		out.NativeSupported = true
		examples(in, &out)
	case "quote":
		seen := map[int64]bool{}
		for _, v := range in.Variants {
			if v.ID <= 0 || seen[v.ID] {
				out.Issue = &p.Issue{Field: "lines", SKU: v.SKU, Message: "Controlla le varianti selezionate.", English: "Check the selected variants."}
				return out
			}
			seen[v.ID] = true
			limit := catalog.MaxQuantity
			if in.ManageStock {
				limit = min(limit, v.Stock)
			}
			packs := max(1, in.Packs)
			available := max(0, limit-v.InCart)
			available -= available % packs
			first := catalog.FirstQuantity(in.Minimum, packs)
			if available < first {
				available = 0
			}
			if v.Quantity > available {
				out.Issue = &p.Issue{Field: "lines", SKU: v.SKU, Message: fmt.Sprintf("Puoi aggiungere ancora %d pezzi.", available), English: fmt.Sprintf("You can add up to %d more pieces.", available)}
				return out
			}
			if v.Quantity < first || v.Quantity%packs != 0 || v.Quantity < 1 || v.Quantity > catalog.MaxQuantity-out.Quantity {
				out.Issue = &p.Issue{Field: "lines", SKU: v.SKU, Message: "Rispetta la quantità minima e il multiplo di confezione.", English: "Enter the minimum quantity or a valid pack multiple."}
				return out
			}
			out.Goods = append(out.Goods, p.GoodsLine{VariantID: v.ID, UnitCents: v.UnitCents, Quantity: v.Quantity, Available: available})
			out.Quantity += v.Quantity
		}
		out.MerchandiseQuantity = in.Existing + int64(out.Quantity)
		out.Offers = offers(c, out.Quantity)
	case "offers", "select":
		for _, run := range in.Runs {
			rows := offers(c, run.Quantity)
			if in.Operation == "offers" {
				out.Offers = rows
				break
			}
			selected, valid := selectedOffers(run.Choices, rows)
			out.Selections = append(out.Selections, p.Selection{Valid: valid, Offers: selected})
		}
	default:
		validate(in, &out)
	}
	return out
}

func examples(in p.Request, out *p.Result) {
	var sample *p.Variant
	for i := range in.Variants {
		v := &in.Variants[i]
		if v.Available && (sample == nil || v.UnitCents < sample.UnitCents || v.UnitCents == sample.UnitCents && v.Stock > sample.Stock) {
			sample = v
		}
	}
	if sample == nil {
		return
	}
	out.SampleSKU = sample.SKU
	limit := catalog.MaxQuantity
	if in.ManageStock {
		limit = min(limit, sample.Stock)
	}
	packs := max(1, in.Packs)
	limit -= limit % packs
	for _, threshold := range []int{10, 50, 100} {
		qty := min(limit, catalog.FirstQuantity(max(threshold, in.Minimum), packs))
		if qty < catalog.FirstQuantity(in.Minimum, packs) || len(out.Examples) > 0 && out.Examples[len(out.Examples)-1].Quantity == qty {
			continue
		}
		row := p.Example{Quantity: qty}
		for _, o := range offers(in.Catalog, qty) {
			if row.Cheapest == nil || o.TotalCents < row.Cheapest.TotalCents {
				row.Cheapest = &o
			}
		}
		out.Examples = append(out.Examples, row)
	}
}

func offers(c p.Catalog, quantity int) []p.Offer {
	rows := []p.Offer{}
	if !c.HasOptions || !c.HasVariants || !c.CodeActive || quantity < c.Minimum || quantity > catalog.MaxQuantity {
		return rows
	}
	var first, current p.Tier
	active := 0
	for _, t := range c.Tiers {
		if !t.Active {
			continue
		}
		active++
		if first.ID == 0 || t.Minimum < first.Minimum {
			first = t
		}
		if t.Minimum <= quantity && t.Minimum > current.Minimum {
			current = t
		}
	}
	if current.ID == 0 {
		return rows
	}
	tiers := map[int64]bool{}
	for _, t := range c.Tiers {
		tiers[t.ID] = t.Active
	}
	for _, b := range c.Combinations {
		if !b.Active || !b.TypeActive || !b.PositionActive || b.Excluded {
			continue
		}
		o := b.Offer
		count := 0
		var setup int64
		for _, r := range b.Prices {
			if !tiers[r.TierID] {
				continue
			}
			count++
			if r.TierID == current.ID {
				o.TierMinimum = current.Minimum
				o.UnitCents = r.UnitCents
				o.SetupCents = r.SetupCents
			}
			if r.TierID == first.ID {
				setup = r.SetupCents
			}
		}
		if count != active {
			continue
		}
		o.PrintCents = o.UnitCents * int64(quantity)
		if quantity < o.GuaranteedQuantity && o.GuaranteedCents > o.PrintCents && o.GuaranteedCents+setup > o.PrintCents+o.SetupCents {
			o.GuaranteedApplied = true
			o.PrintCents = o.GuaranteedCents
			o.SetupCents = setup
		}
		o.TotalCents = o.PrintCents + o.SetupCents
		if !b.SupportsFormat {
			o.A3PercentBP = nil
		}
		if o.A3PercentBP != nil {
			o.A3TotalCents = new(o.TotalCents + (o.TotalCents*(*o.A3PercentBP)+5000)/10000)
		}
		rows = append(rows, o)
	}
	return rows
}

func selectedOffers(choices []p.PrintChoice, offers []p.Offer) ([]p.Offer, bool) {
	if len(choices) > len(offers) {
		return nil, false
	}
	byID := map[int64]p.Offer{}
	for _, offer := range offers {
		byID[offer.ID] = offer
	}
	selected := make([]p.Offer, 0, len(choices))
	positions := map[int64]bool{}
	for _, choice := range choices {
		offer, ok := byID[choice.CombinationID]
		if !ok || positions[offer.PositionID] {
			return nil, false
		}
		if offer.A3TotalCents == nil && choice.Format != "" || offer.A3TotalCents != nil && choice.Format != "A4" && choice.Format != "A3" {
			return nil, false
		}
		selected = append(selected, offer)
		positions[offer.PositionID] = true
	}
	return selected, true
}
