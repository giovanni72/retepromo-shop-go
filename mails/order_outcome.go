package mails

import (
	"context"
	"fmt"

	"go.laravel.com/mail"
)

type OrderOutcome struct {
	Layout           Layout `json:"-"`
	OrderID          int64
	OrderReference   string
	Locale           string
	Refunded         bool
	GrossCents       int64
	Currency         string
	CustomerAreaURL  string
	Summary          *OrderMailSummary `json:",omitempty"`
	ShipmentRecorded bool              `json:",omitempty"`
}

func (m OrderOutcome) Build(ctx context.Context) mail.Message {
	ctx = m.Layout.localizedContext(ctx, m.Locale)
	title := mailText(ctx, "Order cancelled")
	subject := fmt.Sprintf(mailText(ctx, "Order %s cancelled"), orderNumber(m.OrderID, m.OrderReference))
	body := fmt.Sprintf(mailText(ctx, "Your order %s was cancelled."), orderNumber(m.OrderID, m.OrderReference))
	if m.Refunded {
		title = mailText(ctx, "Refund confirmed")
		subject = fmt.Sprintf(mailText(ctx, "Refund confirmed for order %s"), orderNumber(m.OrderID, m.OrderReference))
		body = fmt.Sprintf(mailText(ctx, "A full refund of %s was confirmed for your order %s."), localMoney(m.GrossCents, m.Currency, m.Locale), orderNumber(m.OrderID, m.OrderReference))
		if m.ShipmentRecorded {
			body += "\n" + mailText(ctx, "The order has already shipped.")
		}
	}
	return m.Layout.order(ctx, content{Locale: m.Locale, Subject: subject, Title: title, Intro: body, Summary: m.Summary}, orderNumber(m.OrderID, m.OrderReference), m.CustomerAreaURL, "")
}
