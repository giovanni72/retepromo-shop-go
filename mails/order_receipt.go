package mails

import (
	"fmt"
	"strings"

	"go.laravel.com/mail"
)

type OrderReceipt struct {
	OrderMailSummary
	OrderID             int64
	OrderReference      string
	Locale              string
	Updated             bool
	Paid                bool
	ManualPayment       bool
	PaymentInstructions string
	BankBeneficiary     string
	BankIBAN            string
	BankBIC             string
	CustomerAreaURL     string
}

func (m OrderReceipt) Build() mail.Message {
	var body strings.Builder
	subject := localized(m.Locale, "Riepilogo ordine %s", "Order %s summary")
	intro := localized(m.Locale, "Abbiamo ricevuto il tuo ordine %s.", "We have received your order %s.")
	if m.Updated {
		subject = localized(m.Locale, "Riepilogo aggiornato dell’ordine %s", "Updated summary for order %s")
		intro = localized(m.Locale, "Il tuo ordine %s è stato aggiornato.", "Your order %s was updated.")
	}
	if m.Paid {
		subject = localized(m.Locale, "Ordine %s confermato e pagato", "Order %s confirmed and paid")
		intro = localized(m.Locale, "Il pagamento per il tuo ordine %s è stato confermato.", "Payment for your order %s was confirmed.")
		if m.ManualPayment {
			subject = localized(m.Locale, "Pagamento ricevuto per l’ordine %s", "Payment received for order %s")
			intro = localized(m.Locale, "Abbiamo ricevuto il pagamento per il tuo ordine %s.", "We received payment for your order %s.")
		}
	}
	fmt.Fprintf(&body, intro+"\n\n", orderNumber(m.OrderID, m.OrderReference))
	m.OrderMailSummary.write(&body, m.Locale)
	if !m.Paid && m.PaymentInstructions != "" {
		fmt.Fprintf(&body, "\n%s\n", m.PaymentInstructions)
	}
	if m.Paid {
		fmt.Fprintf(&body, localized(m.Locale, "Importo pagato: %s\n", "Amount paid: %s\n"), localMoney(m.GrossCents, m.Currency, m.Locale))
	}
	if !m.Paid && m.BankIBAN != "" {
		fmt.Fprintf(&body, localized(m.Locale, "\nBeneficiario: %s\nIBAN: %s\n", "\nBeneficiary: %s\nIBAN: %s\n"), m.BankBeneficiary, m.BankIBAN)
		if m.BankBIC != "" {
			fmt.Fprintf(&body, "BIC/SWIFT: %s\n", m.BankBIC)
		}
		paymentReference := m.OrderReference
		if paymentReference == "" {
			paymentReference = "#" + orderNumber(m.OrderID, "")
		}
		fmt.Fprintf(&body, localized(m.Locale, "Causale: Ordine %s\n", "Reference: Order %s\n"), paymentReference)
	}
	return orderMessage(m.Locale, fmt.Sprintf(subject, orderNumber(m.OrderID, m.OrderReference)), strings.TrimRight(body.String(), "\n"), m.CustomerAreaURL, "")
}

func formatMoney(cents int64, currency string) string {
	if currency == "" || currency == "EUR" {
		currency = "€"
	}
	return fmt.Sprintf("%d,%02d %s", cents/100, cents%100, currency)
}
