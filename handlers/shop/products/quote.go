package products

import (
	"context"

	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/customization"
	"app/support/fiscal"
)

type priceExample struct {
	Quantity  int    `json:"quantity"`
	Neutral   int64  `json:"neutral"`
	Printed   *int64 `json:"printed"`
	Technique string `json:"technique,omitempty"`
	Position  string `json:"position,omitempty"`
}
type configuratorData struct {
	Minimum   *int           `json:"minimum"`
	SampleSKU string         `json:"sample_sku"`
	Examples  []priceExample `json:"examples"`
}

func quoteExamples(ctx context.Context, p product, variants []variant, tariff fiscal.Tariff, owner cart.Owner, group customergroups.Group) (*configuratorData, error) {
	engine := services.From(ctx).Configurator.Active()
	if engine == nil || len(variants) == 0 {
		return nil, nil
	}
	minimum, err := engine.Minimum(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	data := &configuratorData{Minimum: minimum, Examples: []priceExample{}}
	var sample *variant
	for i := range variants {
		v := &variants[i]
		if v.Available && (sample == nil || v.PriceCents < sample.PriceCents || (v.PriceCents == sample.PriceCents && v.Stock > sample.Stock)) {
			sample = v
		}
	}
	if sample == nil {
		return nil, nil
	}
	data.SampleSKU = sample.SKU
	existing, err := owner.QuantityForPreview(ctx, group, p.ID)
	if err != nil {
		return nil, err
	}
	limit := catalog.MaxQuantity
	if p.ManageStock {
		limit = min(limit, sample.Stock)
	}
	limit -= limit % max(1, p.Packs)
	for _, threshold := range []int{10, 50, 100} {
		qty := min(limit, catalog.FirstQuantity(max(threshold, p.MinimumQuantity), p.Packs))
		if qty < catalog.FirstQuantity(p.MinimumQuantity, p.Packs) || (len(data.Examples) > 0 && data.Examples[len(data.Examples)-1].Quantity == qty) {
			continue
		}
		cost := group.TierFor(existing + int64(qty)).Unit(sample.PriceCents)
		gross := tariff.Line(cost, qty).Gross
		row := priceExample{Quantity: qty, Neutral: (gross + int64(qty)/2) / int64(qty)}
		if minimum != nil && qty >= *minimum {
			offers, err := engine.Offers(ctx, p.ID, qty)
			if err != nil {
				return nil, err
			}
			var cheapest *customization.Offer
			for i := range offers {
				if cheapest == nil || offers[i].TotalCents < cheapest.TotalCents {
					cheapest = &offers[i]
				}
			}
			if cheapest != nil {
				row.Printed = new((gross + tariff.Line(cheapest.TotalCents, 1).Gross + int64(qty)/2) / int64(qty))
				row.Technique, row.Position = cheapest.Technique, cheapest.Position
			}
		}
		data.Examples = append(data.Examples, row)
	}
	return data, nil
}
