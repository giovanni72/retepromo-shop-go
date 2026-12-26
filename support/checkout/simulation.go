package checkout

import (
	"context"
	"math"
	"slices"

	"app/support/cart"
	"app/support/paymentgateways"
)

func (s *Simulation) MethodsFor(country string) []Method {
	var methods []Method
	if !slices.Contains(s.Coverage.Countries, country) {
		return methods
	}
	for _, m := range s.Methods {
		if m.Active && (slices.Contains(m.Countries, country) || IsCheckoutPayment(m.Kind) && len(m.Countries) == 0) {
			methods = append(methods, m)
		}
	}
	return methods
}

// Price uses the checkout's selection rules. The caller handles disabled countries,
// cart errors and the difference between a suggested and an explicitly requested option.
func (s *Simulation) Price(ctx context.Context, goods cart.Quote, selection Selection) (Quote, error) {
	q := Quote{Currency: s.Settings.Currency, PriceMode: s.Settings.PriceMode, Cart: goods}
	pricing := methodPricing{Selection: selection, defaults: selection.ShippingID == 0, preview: s}
	err := priceSelection(ctx, &q, s.Settings, pricing, s.MethodsFor(goods.Country))
	if selection.ShippingID != 0 && q.Selection.ShippingID != selection.ShippingID ||
		selection.PaymentID != 0 && q.Selection.PaymentID != selection.PaymentID {
		q.Totals = nil
		q.Selection.PaymentID = 0
	}
	return q, err
}

type Probe struct {
	Country string `json:"country"`
	Method  string `json:"method"`
	Kind    string `json:"kind"`
	Amount  int64  `json:"amount,string"`
	Fee     int64  `json:"fee,string"`
	Allowed bool   `json:"allowed"`
}

// Boundaries are method inputs, not fabricated catalogue orders. For a payment
// minimum the amount already includes shipping. Provider limits include all fees.
func (s *Simulation) Boundaries(ctx context.Context, country string, m Method) ([]Probe, error) {
	var results []Probe
	var gateway paymentgateways.Gateway
	if m.ProviderID != nil {
		gateway = s.gateways[*m.ProviderID]
	}
	if m.ThresholdCents > 0 {
		kind := "minimum"
		if IsShipping(m.Kind) {
			kind = "shipping"
		}
		for _, base := range neighbours(m.ThresholdCents) {
			probe := Probe{Country: country, Method: m.Name, Kind: kind, Amount: base}
			option, err := priceOption(ctx, s.Settings, m, base, country, 0, nil)
			if err != nil {
				return nil, err
			}
			if option != nil {
				probe.Fee = option.Fee.Gross
				probe.Allowed = m.Kind != OnlineCheckout || gateway != nil && base <= math.MaxInt64-probe.Fee && gateway.Allows(s.Settings.Currency, base+probe.Fee)
			}
			results = append(results, probe)
		}
	}
	if limits, ok := gateway.(interface {
		AmountRange(string) paymentgateways.AmountRange
	}); ok {
		r := limits.AmountRange(s.Settings.Currency)
		if r.Valid() {
			for _, limit := range []int64{r.Minimum, r.Maximum} {
				for _, value := range neighbours(limit) {
					results = append(results, Probe{Country: country, Method: m.Name, Kind: "gateway", Amount: value, Allowed: gateway.Allows(s.Settings.Currency, value)})
				}
			}
		}
	}
	return results, nil
}

func neighbours(value int64) []int64 {
	values := []int64{value - 1, value}
	if value < math.MaxInt64 {
		values = append(values, value+1)
	}
	return values
}
