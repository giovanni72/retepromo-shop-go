package mails

import (
	"context"
	"fmt"
	"go.laravel.com/lang"
	"strings"
)

type OrderReceiptItem struct {
	Image         string   `json:",omitempty"`
	Variants      []string `json:",omitempty"`
	Name          string
	Quantity      int
	GrossCents    int64
	AmountUnknown bool `json:",omitempty"`
}

type OrderMailSummary struct {
	Greeting        string `json:",omitempty"`
	Items           []OrderReceiptItem
	PaymentName     string
	ShippingName    string
	ShippingCents   int64
	PaymentFeeCents int64
	TaxCents        int64
	CouponCode      string
	CouponCents     int64
	GrossCents      int64
	Currency        string
}

func appendOrderMailSummary(ctx context.Context, body, locale string, summary *OrderMailSummary) string {
	if summary == nil {
		return body
	}
	var full strings.Builder
	full.WriteString(body)
	full.WriteString(lang.Get(ctx, "\n\nOrder summary\n"))
	summary.write(ctx, &full, locale)
	return strings.TrimRight(full.String(), "\n")
}

func (item OrderReceiptItem) label(ctx context.Context, locale, currency string) string {
	label := fmt.Sprintf("%d × %s", item.Quantity, item.Name)
	if !item.AmountUnknown && len(item.Variants) > 0 && item.Quantity > 0 {
		q := int64(item.Quantity)
		unit := item.GrossCents / q
		if item.GrossCents%q >= (q+1)/2 {
			unit++
		}
		label += fmt.Sprintf(lang.Get(ctx, " · %s per piece"), localMoney(unit, currency, locale))
	}
	return label
}
func (summary OrderMailSummary) write(ctx context.Context, body *strings.Builder, locale string) {
	for _, item := range summary.Items {
		body.WriteString(item.label(ctx, locale, summary.Currency))
		if !item.AmountUnknown {
			body.WriteString(" · " + localMoney(item.GrossCents, summary.Currency, locale))
		}
		body.WriteByte('\n')
		for _, variant := range item.Variants {
			fmt.Fprintf(body, "  - %s\n", variant)
		}
	}
	for _, r := range summary.rows(ctx, locale) {
		fmt.Fprintf(body, "%s: %s\n", r.Label, r.Value)
	}
}
func (summary OrderMailSummary) rows(ctx context.Context, locale string) []row {
	var rows []row
	if summary.ShippingName != "" {
		rows = append(rows, row{Label: lang.Get(ctx, "Delivery"), Value: summary.ShippingName})
	}
	if summary.PaymentName != "" {
		rows = append(rows, row{Label: lang.Get(ctx, "Payment"), Value: summary.PaymentName})
	}
	if summary.CouponCode != "" {
		rows = append(rows, row{Label: "Coupon " + summary.CouponCode, Value: "−" + localMoney(summary.CouponCents, summary.Currency, locale)})
	}
	for _, field := range []struct {
		label string
		cents int64
	}{
		{lang.Get(ctx, "Items subtotal"), summary.GrossCents - summary.ShippingCents - summary.PaymentFeeCents},
		{lang.Get(ctx, "Shipping charge"), summary.ShippingCents},
		{lang.Get(ctx, "Payment fee"), summary.PaymentFeeCents},
		{lang.Get(ctx, "Included tax"), summary.TaxCents},
		{lang.Get(ctx, "Total including tax"), summary.GrossCents},
	} {
		rows = append(rows, row{Label: field.label, Value: localMoney(field.cents, summary.Currency, locale)})
	}
	rows[len(rows)-1].Total = true
	return rows
}
