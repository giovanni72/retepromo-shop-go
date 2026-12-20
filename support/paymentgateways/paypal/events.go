package paypal

import (
	pg "app/support/paymentgateways"
	"context"
	"encoding/json"
	"time"
)

var subscriptions = map[string]string{
	"CHECKOUT.ORDER.APPROVED":            "order",
	"CHECKOUT.PAYMENT-APPROVAL.REVERSED": "approval",
	"PAYMENT.CAPTURE.COMPLETED":          "capture",
	"PAYMENT.CAPTURE.PENDING":            "capture",
	"PAYMENT.CAPTURE.DECLINED":           "capture",
	"PAYMENT.CAPTURE.REVERSED":           "reversal",
	"PAYMENT.CAPTURE.REFUNDED":           "refund",
	"PAYMENT.REFUND.PENDING":             "refund",
	"PAYMENT.REFUND.FAILED":              "refund",
}

func (g *Gateway) Verify(ctx context.Context, address string) error {
	var hook struct {
		ID, URL string
		Events  []struct{ Name string } `json:"event_types"`
	}
	if err := g.call(ctx, "/v1/notifications/webhooks/"+g.webhook, "", nil, &hook); err != nil {
		return err
	}
	if hook.ID != g.webhook || hook.URL != address || !g.AllowsReturnURL(address) {
		return invalid
	}
	found := map[string]bool{}
	for _, event := range hook.Events {
		found[event.Name] = true
	}
	for name := range subscriptions {
		if !found[name] && !found["*"] {
			return invalid
		}
	}
	return nil
}
func (g *Gateway) Event(body []byte, signature string, _ time.Time) (pg.Event, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	var headers map[string]string
	if json.Unmarshal([]byte(signature), &headers) != nil || !json.Valid(body) {
		return pg.Event{}, pg.ErrInvalidEvent
	}
	payload := object{"webhook_id": g.webhook, "webhook_event": json.RawMessage(body)}
	for _, key := range []string{"auth_algo", "cert_url", "transmission_id", "transmission_sig", "transmission_time"} {
		if headers[key] == "" || len(headers[key]) > 2048 {
			return pg.Event{}, pg.ErrInvalidEvent
		}
		payload[key] = headers[key]
	}
	var response struct {
		Status string `json:"verification_status"`
	}
	if err := g.call(ctx, "/v1/notifications/verify-webhook-signature", "", payload, &response); err != nil {
		return pg.Event{}, err
	}
	if response.Status != "SUCCESS" {
		return pg.Event{}, pg.ErrInvalidEvent
	}
	var e struct {
		ID       string
		Kind     string `json:"event_type"`
		Resource struct {
			transaction
			Supplementary struct {
				Related struct {
					Order   string `json:"order_id"`
					Capture string `json:"capture_id"`
				} `json:"related_ids"`
			} `json:"supplementary_data"`
		}
	}
	if json.Unmarshal(body, &e) != nil || !identifier.MatchString(e.ID) {
		return pg.Event{}, pg.ErrInvalidEvent
	}
	r := e.Resource
	event := pg.Event{ID: e.ID}
	switch subscriptions[e.Kind] {
	case "order":
		event.SessionID = r.ID
	case "approval":
		event.SessionID = r.Supplementary.Related.Order
		if event.SessionID == "" {
			event.SessionID = r.ID
		}
	case "capture":
		event.SessionID = r.Supplementary.Related.Order
	case "refund":
		event.IntentID = r.parent()
		if event.IntentID == "" {
			event.IntentID = r.Supplementary.Related.Capture
		}
		event.RefundID = r.ID
	case "reversal":
		event.IntentID = r.ID
		event.Reversal = true
	default:
		return pg.Event{}, nil
	}
	if !identifier.MatchString(event.SessionID) && !identifier.MatchString(event.IntentID) || event.RefundID != "" && !identifier.MatchString(event.RefundID) {
		return pg.Event{}, pg.ErrInvalidEvent
	}
	return event, nil
}
