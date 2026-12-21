package mails

import (
	"fmt"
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

func appendOrderMailSummary(body, locale string, summary *OrderMailSummary) string {
	if summary == nil {
		return body
	}
	var full strings.Builder
	full.WriteString(body)
	full.WriteString(localized(locale, "\n\nRiepilogo ordine\n", "\n\nOrder summary\n"))
	summary.write(&full, locale)
	return strings.TrimRight(full.String(), "\n")
}

func (item OrderReceiptItem) label(locale, currency string) string {
	label := fmt.Sprintf("%d × %s", item.Quantity, item.Name)
	if !item.AmountUnknown && len(item.Variants) > 0 && item.Quantity > 0 {
		q := int64(item.Quantity)
		unit := item.GrossCents / q
		if item.GrossCents%q >= (q+1)/2 {
			unit++
		}
		label += fmt.Sprintf(localized(locale, " · %s al pezzo", " · %s per piece"), localMoney(unit, currency, locale))
	}
	return label
}
func (summary OrderMailSummary) write(body *strings.Builder, locale string) {
	for _, item := range summary.Items {
		body.WriteString(item.label(locale, summary.Currency))
		if !item.AmountUnknown {
			body.WriteString(" · " + localMoney(item.GrossCents, summary.Currency, locale))
		}
		body.WriteByte('\n')
		for _, variant := range item.Variants {
			fmt.Fprintf(body, "  - %s\n", variant)
		}
	}
	for _, r := range summary.rows(locale) {
		fmt.Fprintf(body, "%s: %s\n", r.Label, r.Value)
	}
}
func (summary OrderMailSummary) rows(locale string) []row {
	var rows []row
	if summary.ShippingName != "" {
		rows = append(rows, row{Label: localized(locale, "Consegna", "Delivery"), Value: summary.ShippingName})
	}
	if summary.PaymentName != "" {
		rows = append(rows, row{Label: localized(locale, "Pagamento", "Payment"), Value: summary.PaymentName})
	}
	if summary.CouponCode != "" {
		rows = append(rows, row{Label: "Coupon " + summary.CouponCode, Value: "−" + localMoney(summary.CouponCents, summary.Currency, locale)})
	}
	for _, field := range []struct {
		label string
		cents int64
	}{
		{localized(locale, "Totale articoli", "Items subtotal"), summary.GrossCents - summary.ShippingCents - summary.PaymentFeeCents},
		{localized(locale, "Spese di consegna", "Shipping charge"), summary.ShippingCents},
		{localized(locale, "Commissione di pagamento", "Payment fee"), summary.PaymentFeeCents},
		{localized(locale, "IVA compresa", "Included tax"), summary.TaxCents},
		{localized(locale, "Totale IVA inclusa", "Total including tax"), summary.GrossCents},
	} {
		rows = append(rows, row{Label: field.label, Value: localMoney(field.cents, summary.Currency, locale)})
	}
	rows[len(rows)-1].Total = true
	return rows
}
