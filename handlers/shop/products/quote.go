package products

import (
	"context"

	protocol "app/internal/configprotocol"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/customergroups"
	"app/support/customization"
	"app/support/fiscal"
	"app/support/offerpricing"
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
	snapshot, err := customization.Snapshot(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	existing, err := owner.QuantityForPreview(ctx, group, p.ID)
	if err != nil {
		return nil, err
	}
	in := protocol.Request{Operation: "examples", Catalog: snapshot, Minimum: p.MinimumQuantity, Packs: p.Packs, ManageStock: p.ManageStock, Existing: existing, Currency: tariff.Currency, PriceMode: tariff.PriceMode}
	for _, v := range variants {
		in.Variants = append(in.Variants, protocol.Variant{ID: v.ID, SKU: v.SKU, UnitCents: v.PriceCents, Stock: v.Stock, Available: v.Available})
	}
	result, err := engine.Evaluate(ctx, in)
	if err != nil || result.SampleSKU == "" {
		return nil, nil
	}
	var sample *variant
	for i := range variants {
		if variants[i].SKU == result.SampleSKU {
			sample = &variants[i]
			break
		}
	}
	if sample == nil {
		return nil, nil
	}
	prices, err := offerpricing.Load(ctx, []int64{p.ID})
	if err != nil {
		return nil, err
	}
	data := &configuratorData{Minimum: result.Minimum, SampleSKU: sample.SKU, Examples: []priceExample{}}
	for _, example := range result.Examples {
		qty := example.Quantity
		if qty < 1 || qty > catalog.MaxQuantity {
			return nil, nil
		}
		cost := group.TierFor(existing + int64(qty)).Unit(prices.Price(p.ID, sample.ID, existing+int64(qty), sample.PriceCents))
		gross := tariff.Line(cost, qty).Gross
		row := priceExample{Quantity: qty, Neutral: (gross + int64(qty)/2) / int64(qty)}
		if cheapest := example.Cheapest; cheapest != nil {
			row.Printed = new((gross + tariff.Line(cheapest.TotalCents, 1).Gross + int64(qty)/2) / int64(qty))
			row.Technique, row.Position = cheapest.Technique, cheapest.Position
		}
		data.Examples = append(data.Examples, row)
	}
	return data, nil
}
