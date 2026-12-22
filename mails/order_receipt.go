package mails

import (
	"context"
	"fmt"
	"go.laravel.com/lang"
	"strings"

	"go.laravel.com/mail"
)

type OrderReceipt struct {
	Layout Layout `json:"-"`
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

func (m OrderReceipt) Build(ctx context.Context) mail.Message {
	ctx = mailContext(ctx, m.Locale)
	var body strings.Builder
	title := lang.Get(ctx, "Order received!")
	subject := lang.Get(ctx, "Order %s summary")
	intro := lang.Get(ctx, "We have received your order %s.")
	if m.Updated {
		title = lang.Get(ctx, "Updated summary")
		subject = lang.Get(ctx, "Updated summary for order %s")
		intro = lang.Get(ctx, "Your order %s was updated.")
	}
	if m.Paid {
		title = lang.Get(ctx, "Payment received")
		subject = lang.Get(ctx, "Order %s confirmed and paid")
		intro = lang.Get(ctx, "Payment for your order %s was confirmed.")
		if m.ManualPayment {
			subject = lang.Get(ctx, "Payment received for order %s")
			intro = lang.Get(ctx, "We received payment for your order %s.")
		}
	}
	intro = fmt.Sprintf(intro, orderNumber(m.OrderID, m.OrderReference))
	if !m.Paid && m.PaymentInstructions != "" {
		fmt.Fprintf(&body, "\n%s\n", m.PaymentInstructions)
	}
	if m.Paid {
		fmt.Fprintf(&body, lang.Get(ctx, "Amount paid: %s\n"), localMoney(m.GrossCents, m.Currency, m.Locale))
	}
	if !m.Paid && m.BankIBAN != "" {
		fmt.Fprintf(&body, lang.Get(ctx, "\nBeneficiary: %s\nIBAN: %s\n"), m.BankBeneficiary, m.BankIBAN)
		if m.BankBIC != "" {
			fmt.Fprintf(&body, "BIC/SWIFT: %s\n", m.BankBIC)
		}
		paymentReference := m.OrderReference
		if paymentReference == "" {
			paymentReference = "#" + orderNumber(m.OrderID, "")
		}
		fmt.Fprintf(&body, lang.Get(ctx, "Reference: Order %s\n"), paymentReference)
	}
	ref := orderNumber(m.OrderID, m.OrderReference)
	return m.Layout.order(ctx, content{Locale: m.Locale, Subject: fmt.Sprintf(subject, ref), Title: title, Intro: intro, Extra: strings.TrimSpace(body.String()), Summary: &m.OrderMailSummary}, ref, m.CustomerAreaURL, "")
}

func formatMoney(cents int64, currency string) string {
	if currency == "" || currency == "EUR" {
		currency = "€"
	}
	return fmt.Sprintf("%d,%02d %s", cents/100, cents%100, currency)
}
