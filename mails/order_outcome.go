package mails

import (
	"context"
	"fmt"
	"go.laravel.com/lang"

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
	ctx = mailContext(ctx, m.Locale)
	title := lang.Get(ctx, "Order cancelled")
	subject := fmt.Sprintf(lang.Get(ctx, "Order %s cancelled"), orderNumber(m.OrderID, m.OrderReference))
	body := fmt.Sprintf(lang.Get(ctx, "Your order %s was cancelled."), orderNumber(m.OrderID, m.OrderReference))
	if m.Refunded {
		title = lang.Get(ctx, "Refund confirmed")
		subject = fmt.Sprintf(lang.Get(ctx, "Refund confirmed for order %s"), orderNumber(m.OrderID, m.OrderReference))
		body = fmt.Sprintf(lang.Get(ctx, "A full refund of %s was confirmed for your order %s."), localMoney(m.GrossCents, m.Currency, m.Locale), orderNumber(m.OrderID, m.OrderReference))
		if m.ShipmentRecorded {
			body += "\n" + lang.Get(ctx, "The order has already shipped.")
		}
	}
	return m.Layout.order(ctx, content{Locale: m.Locale, Subject: subject, Title: title, Intro: body, Summary: m.Summary}, orderNumber(m.OrderID, m.OrderReference), m.CustomerAreaURL, "")
}
