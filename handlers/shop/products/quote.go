package products

import (
	"context"
	"math"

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
	Quantity   int    `json:"quantity"`
	NeutralNet int64  `json:"neutral_net"`
	PrintedNet *int64 `json:"printed_net"`
	Neutral    int64  `json:"neutral"`
	Printed    *int64 `json:"printed"`
	Technique  string `json:"technique,omitempty"`
	Position   string `json:"position,omitempty"`
}
type configuratorData struct {
	Native          bool           `json:"native,omitempty"`
	QuantityLayout  string         `json:"quantity_layout"`
	StockByVariant  map[int64]int  `json:"stock_by_variant,omitempty"`
	InCartByVariant map[int64]int  `json:"in_cart_by_variant,omitempty"`
	Minimum         *int           `json:"minimum"`
	SampleSKU       string         `json:"sample_sku"`
	Examples        []priceExample `json:"examples"`
}

func quoteExamples(ctx context.Context, promo catalog.Promotion, p product, variants []variant, tariff fiscal.Tariff, owner cart.Owner, group customergroups.Group, inCart map[int64]int) (*configuratorData, error) {
	engine := services.From(ctx).Configurator.Active()
	if engine == nil || len(variants) == 0 {
		return nil, nil
	}
	snapshot, err := customization.Snapshot(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var existing int64
	if inCart == nil {
		existing, err = owner.QuantityForPreview(ctx, group, p.ID)
		if err != nil {
			return nil, err
		}
	} else {
		for _, quantity := range inCart {
			existing += int64(quantity)
		}
	}
	in := protocol.Request{Operation: "examples", Catalog: snapshot, Minimum: p.MinimumQuantity, Packs: p.Packs, ManageStock: p.ManageStock, Existing: existing, Currency: tariff.Currency, PriceMode: tariff.PriceMode}
	for _, v := range variants {
		in.Variants = append(in.Variants, protocol.Variant{ID: v.ID, SKU: v.SKU, UnitCents: promo.Price(v.PriceCents, v.ID), Stock: v.Stock, Available: v.Available})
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
	if err := customization.Translate(ctx, &result); err != nil {
		return nil, err
	}
	data := &configuratorData{Native: result.NativeSupported, QuantityLayout: settings.QuantityLayout, Minimum: result.Minimum, SampleSKU: sample.SKU, Examples: []priceExample{}}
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
		cost, valid := promo.Unit(sample.PriceCents, sample.ID, group.TierFor(existing+int64(qty)))
		amount, ok := tariff.CheckedLine(cost, qty)
		if !valid || !ok || amount.Gross > math.MaxInt64-int64(qty)/2 {
			continue
		}
		gross := amount.Gross
		row := priceExample{Quantity: qty, NeutralNet: (amount.Net + int64(qty)/2) / int64(qty), Neutral: (gross + int64(qty)/2) / int64(qty)}
		if cheapest := example.Cheapest; cheapest != nil {
			printing := tariff.Line(cheapest.TotalCents, 1).Gross
			if printing > math.MaxInt64-gross-int64(qty)/2 {
				continue
			}
			row.PrintedNet = new((amount.Net + tariff.Line(cheapest.TotalCents, 1).Net + int64(qty)/2) / int64(qty))
			row.Printed = new((gross + printing + int64(qty)/2) / int64(qty))
			row.Technique, row.Position = cheapest.Technique, cheapest.Position
		}
		data.Examples = append(data.Examples, row)
	}
	return data, nil
}
