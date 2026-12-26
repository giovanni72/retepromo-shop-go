package paypal

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pg "app/support/paymentgateways"
)

func TestPayPalREST(t *testing.T) {
	ctx := context.Background()
	requests := map[string]string{}
	tokenCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/v1/oauth2/token" {
			user, secret, _ := r.BasicAuth()
			if user != "client" || secret != "secret" {
				t.Error("wrong credentials")
			}
			tokenCalls++
			fmt.Fprint(w, `{"access_token":"access","expires_in":300}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer access" {
			t.Error("missing access token")
		}
		if r.Method == "POST" && !strings.Contains(path, "verify-webhook") {
			key := r.Header.Get("PayPal-Request-Id")
			if key == "" || requests[path] != "" && key != requests[path] {
				t.Error("unstable request ID")
			}
			requests[path] = key
		}
		switch path {
		case orders:
			raw, _ := io.ReadAll(r.Body)
			for _, part := range []string{"SET_PROVIDED_ADDRESS", "Via Roma 11", "PAY_NOW", "12.20", "en-US"} {
				if !strings.Contains(string(raw), part) {
					t.Error("missing", part)
				}
			}
			fmt.Fprint(w, `{"id":"ORD","intent":"CAPTURE","status":"PAYER_ACTION_REQUIRED","purchase_units":[{"reference_id":"ref","payee":{"merchant_id":"SHOP"},"amount":{"currency_code":"EUR","value":"12.20"}}],"links":[{"rel":"payer-action","href":"https://www.sandbox.paypal.com/checkoutnow?token=ORD"}]}`)
		case orders + "/ORD/capture":
			fmt.Fprint(w, `{"id":"ORD"}`)
		case orders + "/ORD":
			fmt.Fprint(w, `{"id":"ORD","intent":"CAPTURE","status":"COMPLETED","purchase_units":[{"reference_id":"ref","payee":{"merchant_id":"SHOP"},"amount":{"currency_code":"EUR","value":"12.20"},"payments":{"captures":[{"id":"CAP","status":"COMPLETED","amount":{"value":"12.20","currency_code":"EUR"}}]}}]}`)
		case captures + "CAP":
			fmt.Fprint(w, `{"id":"CAP","status":"COMPLETED","amount":{"value":"12.20","currency_code":"EUR"}}`)
		case captures + "PART":
			fmt.Fprint(w, `{"id":"PART","status":"PARTIALLY_REFUNDED","amount":{"value":"12.20","currency_code":"EUR"}}`)
		case captures + "PART/refund":
			var body struct{ Amount money }
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Amount.Value != "3.15" || body.Amount.Currency != "EUR" {
				t.Errorf("partial amount: %v %v", body, err)
			}
			fmt.Fprint(w, `{"id":"REF2","status":"COMPLETED","amount":{"value":"3.15","currency_code":"EUR"},"links":[{"rel":"up","href":"https://api.sandbox.paypal.com/v2/payments/captures/PART"}]}`)
		case captures + "CAP/refund", "/v2/payments/refunds/REF":
			fmt.Fprint(w, `{"id":"REF","status":"COMPLETED","amount":{"value":"12.20","currency_code":"EUR"},"links":[{"rel":"up","href":"https://api.sandbox.paypal.com/v2/payments/captures/CAP"}]}`)
		case "/v1/notifications/webhooks/HOOK":
			fmt.Fprint(w, `{"id":"HOOK","url":"https://shop.test/hook","event_types":[{"name":"*"}]}`)
		case "/v1/notifications/verify-webhook-signature":
			var payload object
			if json.NewDecoder(r.Body).Decode(&payload) != nil || payload["webhook_id"] != "HOOK" || payload["webhook_event"] == nil {
				t.Error("verification payload")
			}
			if payload["transmission_sig"] != "signed" {
				fmt.Fprint(w, `{"verification_status":"FAILURE"}`)
				return
			}
			fmt.Fprint(w, `{"verification_status":"SUCCESS"}`)
		default:
			t.Error("unexpected operation", path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	g := New("sandbox", "SHOP", "client", "secret", "HOOK")
	g.base = server.URL
	if g.Verify(ctx, "https://shop.test/hook") != nil || g.Verify(ctx, "https://other.test/hook") == nil {
		t.Fatal("webhook binding")
	}
	charge := pg.Charge{Currency: "EUR", Cents: 1220, Reference: "ref", Locale: "en", ReturnURL: "https://shop.test/receipt", Shipping: &pg.ShippingAddress{Street: "Via Roma", Number: "11", Country: "IT", City: "Roma", Postal: "00100"}}
	for range 2 {
		s, err := g.Create(ctx, charge)
		if err != nil || s.State != pg.Open || s.URL == "" || s.Cents != 1220 {
			t.Fatal(s, err)
		}
	}
	paid, err := g.Capture(ctx, "ORD", "ref")
	if err != nil || paid.Intent != "CAP" || paid.State != pg.Paid {
		t.Fatal(paid, err)
	}
	if _, err := g.CreateRefund(ctx, "CAP", 1220, "USD", "ref"); err == nil || requests[captures+"CAP/refund"] != "" {
		t.Fatal("currency mismatch must stop before refund POST")
	}
	partial, err := g.CreateRefund(ctx, "PART", 315, "EUR", "partial-ref")
	if err != nil || partial.Cents != 315 || partial.IntentID != "PART" {
		t.Fatal(partial, err)
	}
	refund, err := g.CreateRefund(ctx, "CAP", 1220, "EUR", "ref")
	if err != nil || refund.IntentID != "CAP" || refund.State != pg.RefundSucceeded {
		t.Fatal(refund, err)
	}
	if got, e := g.InspectRefund(ctx, "REF"); e != nil || got != refund {
		t.Fatal(got, e)
	}
	if tokenCalls != 1 || len(requests) != 4 || requests[captures+"PART/refund"] == requests[captures+"CAP/refund"] || requests[orders] == requests[orders+"/ORD/capture"] {
		t.Fatal("token or idempotency")
	}
	sig := `{"auth_algo":"RSA","cert_url":"url","transmission_id":"id","transmission_sig":"signed","transmission_time":"time"}`
	event := []byte(`{"id":"event","event_type":"PAYMENT.CAPTURE.REFUNDED","resource":{"id":"REF","links":[{"rel":"up","href":"https://api.sandbox.paypal.com/v2/payments/captures/CAP"}]}}`)
	if e, err := g.Event(event, sig, time.Now()); err != nil || e.IntentID != "CAP" || e.RefundID != "REF" {
		t.Fatal(e, err)
	}
	if _, err := g.Event(event, strings.ReplaceAll(sig, "signed", "bad"), time.Now()); err != pg.ErrInvalidEvent {
		t.Fatal(err)
	}
}
func TestPayPalIdentityAndState(t *testing.T) {
	g := New("live", "SHOP", "client", "secret", "HOOK")
	if g.AllowsReturnURL("http://shop.test") || g.Allows("RON", 100) || len(AmountLimits()) != 12 {
		t.Fatal("invalid policy")
	}
	for input, want := range map[string]int64{"12.20": 1220, "0.01": 1, "12.345": -1, "-1.00": -1, "1e2": -1} {
		if (money{Value: input}).cents() != want {
			t.Error(input)
		}
	}
	o := order{ID: "ORDER", Intent: "CAPTURE", Status: "APPROVED", Units: []unit{{Reference: "ref", Amount: money{"EUR", "12.20"}}}}
	check := func(want string) {
		t.Helper()
		s, e := g.session(o)
		if e != nil || s.State != want {
			t.Fatal(s, e)
		}
	}
	check(pg.Review)
	u := &o.Units[0]
	u.Payee.Merchant = "SHOP"
	check(pg.Approved)
	o.Status = "CREATED"
	o.Links = []link{{"approve", "https://www.paypal.com.other.test/checkoutnow?token=ORDER"}}
	check(pg.Review)
	o.Status = "COMPLETED"
	check(pg.Review)
	u.Payments.Captures = []transaction{{ID: "CAP", Amount: money{"USD", "12.20"}, Status: "COMPLETED"}}
	check(pg.Review)
	c := &u.Payments.Captures[0]
	c.Amount = money{"EUR", "12.21"}
	check(pg.Review)
	c.Amount = u.Amount
	c.Status = "PENDING"
	check(pg.Processing)
	c.Status = "COMPLETED"
	check(pg.Paid)
	u.Payments.Captures = append(u.Payments.Captures, *c)
	check(pg.Review)
}
