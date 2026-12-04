package mails

import (
	"fmt"
	"html"
	"strconv"
	"strings"

	"go.laravel.com/mail"
)

const (
	StaffOrder  = "staff_order"
	StaffCancel = "staff_cancel"
	Payment     = "payment"
	Shipment    = "shipment"
	Delivery    = "delivery"
	Tracking    = "tracking"
)

type OrderNotice struct {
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

func (m OrderNotice) Build() mail.Message {
	var subject, body, trackingURL string
	if m.Locale == "en" {
		switch m.Kind {
		case StaffOrder:
			subject, body = "New order %s", "A new order was placed by %s."
		case StaffCancel:
			subject, body = "Order %s cancelled", "The order placed by %s was cancelled."
		case Payment:
			subject, body = "Payment received for order %s", "We have received your payment of %s."
		case Shipment:
			subject, body = "Order %s shipped", "Your order has shipped."
		case Delivery:
			subject, body = "Order %s delivered", "Your order has been delivered."
		case Tracking:
			subject, body = "Tracking updated for order %s", "The shipping information for your order has changed."
		}
	} else {
		switch m.Kind {
		case StaffOrder:
			subject, body = "Nuovo ordine %s", "%s ha effettuato un nuovo ordine."
		case StaffCancel:
			subject, body = "Ordine %s annullato", "L’ordine di %s è stato annullato."
		case Payment:
			subject, body = "Pagamento ricevuto per l’ordine %s", "Abbiamo ricevuto il tuo pagamento di %s."
		case Shipment:
			subject, body = "Ordine %s spedito", "Il tuo ordine è stato spedito."
		case Delivery:
			subject, body = "Ordine %s consegnato", "Il tuo ordine è stato consegnato."
		case Tracking:
			subject, body = "Tracciamento aggiornato per l’ordine %s", "Le informazioni di spedizione del tuo ordine sono cambiate."
		}
	}
	switch m.Kind {
	case StaffOrder, StaffCancel:
		body = fmt.Sprintf(body, m.CustomerName)
		if m.Summary == nil {
			body += "\n" + localized(m.Locale, "Totale: ", "Total: ") + localMoney(m.GrossCents, m.Currency, m.Locale)
		}
	case Payment:
		body = fmt.Sprintf(body, localMoney(m.GrossCents, m.Currency, m.Locale))
	case Shipment, Tracking, Delivery:
		if m.Kind == Tracking && m.Delivered {
			body = localized(m.Locale, "Il tracciamento del tuo ordine è stato aggiornato dopo la consegna.",
				"The tracking details for your order were updated after delivery.")
		}
		trackingURL = m.TrackingURL
		if m.TrackingCarrier != "" {
			body += "\n" + localized(m.Locale, "Corriere: ", "Carrier: ") + m.TrackingCarrier
		}
		if m.TrackingCode != "" {
			body += "\n" + localized(m.Locale, "Codice di tracciamento: ", "Tracking number: ") + m.TrackingCode
		}
	}
	body = appendOrderMailSummary(body, m.Locale, m.Summary)
	if m.Kind == StaffOrder && m.PaymentInstructions != "" {
		body += "\n\n" + m.PaymentInstructions
	}
	return orderMessage(m.Locale, fmt.Sprintf(subject, orderNumber(m.OrderID, m.OrderReference)), body, m.DetailURL, trackingURL)
}

func orderNumber(id int64, reference string) string {
	if reference != "" {
		return reference
	}
	return strconv.FormatInt(id, 10)
}

func orderMessage(locale, subject, body, detailURL, trackingURL string) mail.Message {
	paragraphs := strings.ReplaceAll(html.EscapeString(body), "\n", "<br>")
	for _, link := range []struct{ label, url string }{
		{localized(locale, "Segui la spedizione", "Track your shipment"), trackingURL},
		{localized(locale, "Dettaglio ordine", "Order details"), detailURL},
	} {
		if link.url == "" {
			continue
		}
		body += "\n\n" + link.label + ": " + link.url
		paragraphs += `</p><p><a href="` + html.EscapeString(link.url) + `">` + html.EscapeString(link.label) + `</a>`
	}
	return mail.Message{
		Subject: subject, Text: body + "\n",
		HTML: `<!doctype html><html lang="` + localized(locale, "it", "en") + `"><body><h1>` +
			html.EscapeString(subject) + `</h1><p>` + paragraphs + `</p></body></html>`,
	}
}

func localized(locale, italian, english string) string {
	if locale == "en" {
		return english
	}
	return italian
}

func localMoney(cents int64, currency, locale string) string {
	value := formatMoney(cents, currency)
	if locale == "en" {
		return strings.Replace(value, ",", ".", 1)
	}
	return value
}
