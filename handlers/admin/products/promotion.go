package products

import (
	"context"
	"go.laravel.com/lang"
	"time"

	"go.laravel.com/db"

	"app/support/catalog"
)

type promotionInput struct {
	Mode    string `json:"mode"`
	Enabled bool   `json:"enabled"`
	Value   string `json:"value"`
	From    string `json:"from"`
	To      string `json:"to"`
	Stack   bool   `json:"stack"`
	Badge   bool   `json:"badge"`
}

func (p *promotionInput) apply(ctx context.Context, values db.Values, variable bool) error {
	if p == nil {
		return nil
	}
	if p.Mode != "fixed" && p.Mode != "percent" && (p.Mode != "variant" || !variable) {
		return catalog.Invalid("promotion.mode", lang.Get(ctx, "Choose a valid product mode."))
	}
	for key, s := range map[string]string{"from": p.From, "to": p.To} {
		if s != "" {
			if _, err := time.Parse(time.DateOnly, s); err != nil || s < "0001-01-01" {
				return catalog.Invalid("promotion."+key, lang.Get(ctx, "Enter a valid date."))
			}
		}
	}
	if p.To != "" && p.From > p.To {
		return catalog.Invalid("promotion.to", lang.Get(ctx, "The end date must be on or after the start date."))
	}
	var amount int64
	if p.Mode != "variant" && (p.Enabled || p.Value != "") {
		n, ok := catalog.PriceCents(p.Value)
		if !ok || n <= 0 || p.Mode == "percent" && n >= 10000 {
			return catalog.Invalid("promotion.value", lang.Get(ctx, "Enter a positive value with up to two decimals. The discount must be below 100%."))
		}
		if base, ok := values["price_cents"].(int64); ok && !variable && p.Enabled && p.Mode == "fixed" && n >= base {
			return catalog.Invalid("promotion.value", lang.Get(ctx, "The special price must be lower than the regular price."))
		}
		amount = n
	}
	values["promotion_mode"], values["promotion_enabled"], values["promotion_value"] = p.Mode, p.Enabled, amount
	values["promotion_from"], values["promotion_to"] = p.From, p.To
	values["promotion_stack"], values["promotion_badge"] = p.Stack, p.Badge
	return nil
}
