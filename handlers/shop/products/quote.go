package products

import (
	"context"
	"errors"

	protocol "app/internal/configprotocol"
	"app/services"
	"app/support/cart"
	"app/support/catalog"
	"app/support/checkout"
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
	QuantityLayout  string         `json:"quantity_layout"`
	StockByVariant  map[int64]int  `json:"stock_by_variant,omitempty"`
	InCartByVariant map[int64]int  `json:"in_cart_by_variant,omitempty"`
	Minimum         *int           `json:"minimum"`
	SampleSKU       string         `json:"sample_sku"`
	Examples        []priceExample `json:"examples"`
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
	var existing int64
	var inCart map[int64]int
	if p.ManageStock {
		_, inCart, err = owner.ConfigurationCapacity(ctx, p.ID)
		for _, quantity := range inCart {
			existing += int64(quantity)
		}
	}
	if !p.ManageStock || errors.Is(err, cart.ErrMergeLimit) {
		existing, err = owner.QuantityForPreview(ctx, group, p.ID)
	}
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
	settings, err := checkout.LoadSettings(ctx)
	if err != nil {
		return nil, err
	}
	data := &configuratorData{QuantityLayout: settings.QuantityLayout, Minimum: result.Minimum, SampleSKU: sample.SKU, Examples: []priceExample{}}
	if p.ManageStock {
		data.InCartByVariant = inCart
		data.StockByVariant = make(map[int64]int, len(variants))
		for _, v := range variants {
			data.StockByVariant[v.ID] = v.Stock
		}
	}
	for _, example := range result.Examples {
		qty := example.Quantity
		if qty < 1 || qty > catalog.MaxQuantity {
			return nil, nil
		}
		cost := group.TierFor(existing + int64(qty)).Unit(sample.PriceCents)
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
