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
	title := localized(m.Locale, "Ordine annullato", "Order cancelled")
	subject := fmt.Sprintf(localized(m.Locale, "Ordine %s annullato", "Order %s cancelled"), orderNumber(m.OrderID, m.OrderReference))
	body := fmt.Sprintf(localized(m.Locale, "Ti confermiamo l’annullamento del tuo ordine %s.", "Your order %s was cancelled."), orderNumber(m.OrderID, m.OrderReference))
	if m.Refunded {
		title = localized(m.Locale, "Rimborso confermato", "Refund confirmed")
		subject = fmt.Sprintf(localized(m.Locale, "Rimborso ordine %s confermato", "Refund confirmed for order %s"), orderNumber(m.OrderID, m.OrderReference))
		body = fmt.Sprintf(localized(m.Locale, "È stato confermato il rimborso integrale di %s per il tuo ordine %s.",
			"A full refund of %s was confirmed for your order %s."), localMoney(m.GrossCents, m.Currency, m.Locale), orderNumber(m.OrderID, m.OrderReference))
		if m.ShipmentRecorded {
			body += "\n" + localized(m.Locale, "La spedizione dell’ordine risulta già registrata.", "The order has already shipped.")
		}
	}
	return m.Layout.order(content{Locale: m.Locale, Subject: subject, Title: title, Intro: body, Summary: m.Summary}, orderNumber(m.OrderID, m.OrderReference), m.CustomerAreaURL, "")
}
