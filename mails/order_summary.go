package mails

import (
	"fmt"
	"strings"
)

type OrderReceiptItem struct {
	Variants      []string `json:",omitempty"`
	Name          string
	Quantity      int
	GrossCents    int64
	AmountUnknown bool `json:",omitempty"`
}

type OrderMailSummary struct {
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

func (summary OrderMailSummary) write(body *strings.Builder, locale string) {
	for _, item := range summary.Items {
		fmt.Fprintf(body, "%d × %s", item.Quantity, item.Name)
		if !item.AmountUnknown {
			if len(item.Variants) > 0 && item.Quantity > 0 {
				quantity := int64(item.Quantity)
				unit := item.GrossCents / quantity
				if item.GrossCents%quantity >= (quantity+1)/2 {
					unit++
				}
				fmt.Fprintf(body, localized(locale, " · %s al pezzo", " · %s per piece"), localMoney(unit, summary.Currency, locale))
			}
			fmt.Fprintf(body, " · %s", localMoney(item.GrossCents, summary.Currency, locale))
		}
		body.WriteByte('\n')
		for _, variant := range item.Variants {
			fmt.Fprintf(body, "  - %s\n", variant)
		}
	}
	if summary.ShippingName != "" {
		fmt.Fprintf(body, localized(locale, "\nConsegna: %s\n", "\nDelivery: %s\n"), summary.ShippingName)
	}
	if summary.PaymentName != "" {
		fmt.Fprintf(body, localized(locale, "Pagamento: %s\n", "Payment: %s\n"), summary.PaymentName)
	}
	if summary.CouponCode != "" {
		fmt.Fprintf(body, "Coupon %s: −%s\n", summary.CouponCode, localMoney(summary.CouponCents, summary.Currency, locale))
	}
	for _, row := range []struct {
		label string
		cents int64
	}{
		{localized(locale, "Totale articoli", "Items subtotal"), summary.GrossCents - summary.ShippingCents - summary.PaymentFeeCents},
		{localized(locale, "Spese di consegna", "Shipping charge"), summary.ShippingCents},
		{localized(locale, "Commissione di pagamento", "Payment fee"), summary.PaymentFeeCents},
		{localized(locale, "IVA compresa", "Included tax"), summary.TaxCents},
		{localized(locale, "Totale IVA inclusa", "Total including tax"), summary.GrossCents},
	} {
		fmt.Fprintf(body, "%s: %s\n", row.label, localMoney(row.cents, summary.Currency, locale))
	}
}
