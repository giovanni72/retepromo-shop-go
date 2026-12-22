package mails

import (
	"context"
	"fmt"
	"go.laravel.com/lang"
	"strconv"
	"strings"

	"go.laravel.com/mail"
)

const (
	StatusChange = "status"
	StaffOrder   = "staff_order"
	StaffCancel  = "staff_cancel"
	Payment      = "payment"
	Shipment     = "shipment"
	Delivery     = "delivery"
	Tracking     = "tracking"
)

type OrderNotice struct {
	StatusSubject       string `json:",omitempty"`
	StatusBody          string `json:",omitempty"`
	ShowSummary         bool   `json:",omitempty"`
	Layout              Layout `json:"-"`
	OrderID             int64
	OrderReference      string
	Kind                string
	Locale              string
	CustomerName        string
	TrackingCode        string
	TrackingCarrier     string
	TrackingURL         string
	GrossCents          int64
	Currency            string
	DetailURL           string
	Summary             *OrderMailSummary `json:",omitempty"`
	PaymentInstructions string            `json:",omitempty"`
	Delivered           bool              `json:",omitempty"`
}

func (m OrderNotice) Build(ctx context.Context) mail.Message {
	ctx = mailContext(ctx, m.Locale)
	if m.Kind == StatusChange {
		if !m.ShowSummary {
			m.Summary = nil
		}
		return m.Layout.order(ctx, content{Locale: m.Locale, Subject: m.StatusSubject, Title: m.StatusSubject, Intro: m.StatusBody, Summary: m.Summary}, orderNumber(m.OrderID, m.OrderReference), m.DetailURL, m.TrackingURL)
	}
	var subject, body, trackingURL string
	switch m.Kind {
	case StaffOrder:
		subject, body = lang.Get(ctx, "New order %s"), lang.Get(ctx, "A new order was placed by %s.")
	case StaffCancel:
		subject, body = lang.Get(ctx, "Order %s cancelled"), lang.Get(ctx, "The order placed by %s was cancelled.")
	case Payment:
		subject, body = lang.Get(ctx, "Payment received for order %s"), lang.Get(ctx, "We have received your payment of %s.")
	case Shipment:
		subject, body = lang.Get(ctx, "Order %s shipped"), lang.Get(ctx, "Your order has shipped.")
	case Delivery:
		subject, body = lang.Get(ctx, "Order %s delivered"), lang.Get(ctx, "Your order has been delivered.")
	case Tracking:
		subject, body = lang.Get(ctx, "Tracking updated for order %s"), lang.Get(ctx, "The shipping information for your order has changed.")

	}
	switch m.Kind {
	case StaffOrder, StaffCancel:
		body = fmt.Sprintf(body, m.CustomerName)
		if m.Summary == nil {
			body += "\n" + lang.Get(ctx, "Total: ") + localMoney(m.GrossCents, m.Currency, m.Locale)
		}
	case Payment:
		body = fmt.Sprintf(body, localMoney(m.GrossCents, m.Currency, m.Locale))
	case Shipment, Tracking, Delivery:
		if m.Kind == Tracking && m.Delivered {
			body = lang.Get(ctx, "The tracking details for your order were updated after delivery.")
		}
		trackingURL = m.TrackingURL
		if m.TrackingCarrier != "" {
			body += "\n" + lang.Get(ctx, "Carrier: ") + m.TrackingCarrier
		}
		if m.TrackingCode != "" {
			body += "\n" + lang.Get(ctx, "Tracking number: ") + m.TrackingCode
		}
	}
	extra := ""
	if m.Kind == StaffOrder && m.PaymentInstructions != "" {
		extra = m.PaymentInstructions
	}
	ref := orderNumber(m.OrderID, m.OrderReference)
	title := strings.Replace(subject, " %s", "", 1)
	switch m.Kind {
	case Tracking:
		title = lang.Get(ctx, "Tracking updated")
	case Payment:
		title = lang.Get(ctx, "Payment received")
	}
	return m.Layout.order(ctx, content{Locale: m.Locale, Subject: fmt.Sprintf(subject, ref), Title: title, Intro: body, Extra: extra, Summary: m.Summary}, ref, m.DetailURL, trackingURL)
}

func orderNumber(id int64, reference string) string {
	if reference != "" {
		return reference
	}
	return strconv.FormatInt(id, 10)
}

func localMoney(cents int64, currency, locale string) string {
	value := formatMoney(cents, currency)
	if locale == "en" {
		return strings.Replace(value, ",", ".", 1)
	}
	return value
}
