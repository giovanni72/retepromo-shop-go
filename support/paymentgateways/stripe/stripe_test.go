package stripe

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"app/support/fiscal"
	"app/support/paymentgateways"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestStripeAmountLimitsMatchStoreCurrencies(t *testing.T) {
	minimum := map[string]int64{
		"EUR": 50, "USD": 50, "AUD": 50, "CAD": 50, "CHF": 50, "NZD": 50, "GBP": 30,
		"CZK": 1500, "DKK": 250, "NOK": 300, "SEK": 300, "PLN": 200, "RON": 200,
	}
	gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
	currencies, limits := fiscal.Currencies(), AmountLimits()
	if len(limits) != len(currencies) || len(limits) != len(minimum) {
		t.Fatal("Stripe limits and store currencies do not match")
	}
	for _, currency := range currencies {
		low, high := minimum[currency], int64(99_999_999)
		if !gateway.Allows(currency, low) || !gateway.Allows(currency, high) ||
			gateway.Allows(currency, low-1) || gateway.Allows(currency, high+1) {
			t.Errorf("%s must accept only amounts from %d to %d inclusive", currency, low, high)
		}
	}
	delete(limits, "EUR")
	if !gateway.Allows("EUR", 50) || gateway.Allows("JPY", 500) || gateway.Allows("", 0) {
		t.Fatal("the advertised limits changed or an unknown currency was accepted")
	}
}

func TestStripeTemporarySandboxCredentialsOnlyAllowTestMode(t *testing.T) {
	gateway := NewWithElements("acct_fixture", "rkcs_test_fixture", "whsec_fixture", "pk_test_fixture")
	if gateway == nil || gateway.Scope() != "acct_fixture:test" || !gateway.validSessionID("cs_test_fixture") ||
		gateway.validSessionID("cs_live_fixture") || New("acct_fixture", "rkcs_test_", "whsec_fixture") != nil ||
		NewWithElements("acct_fixture", "rkcs_test_fixture", "whsec_fixture", "pk_live_fixture") != nil {
		t.Fatal("unexpected environment for a temporary Stripe sandbox")
	}
}

func TestStripeHostedSessionValidatesAccountAndProviderResponse(t *testing.T) {
	gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
	var calls []string
	gateway.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Path)
		if r.URL.Host != "api.stripe.com" || r.Header.Get("Stripe-Version") != apiVersion {
			t.Fatal("unexpected Stripe target or version")
		}
		key, password, ok := r.BasicAuth()
		if !ok || key != "sk_test_fixture" || password != "" {
			t.Fatal("unexpected test authentication")
		}
		var payload string
		switch r.URL.Path {
		case "/v1/account":
			payload = `{"id":"acct_fixture"}`
		case "/v1/checkout/sessions":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Header.Get("Idempotency-Key") != "reference" || r.Form.Get("client_reference_id") != "reference" ||
				r.Form.Get("line_items[0][price_data][unit_amount]") != "2440" ||
				r.Form.Get("line_items[0][price_data][currency]") != "gbp" ||
				r.Form.Get("adaptive_pricing[enabled]") != "false" || r.Form.Get("allowed_payment_method_types[0]") != "card" ||
				r.Form.Has("payment_method_types[0]") ||
				r.Form.Has("locale") {
				t.Fatal("unexpected checkout parameters")
			}
			payload = `{"id":"cs_test_fixture","object":"checkout.session","mode":"payment","status":"open","payment_status":"unpaid",
				"client_reference_id":"reference","currency":"gbp","amount_total":2440,"url":"https://checkout.stripe.com/g/pay/cs_test_fixture#session"}`
		case "/v1/checkout/sessions/cs_test_fixture":
			if r.URL.Query().Get("expand[]") != "payment_intent.latest_charge" {
				t.Fatal("the request must retrieve the captured Charge")
			}
			payload = `{"id":"cs_test_fixture","object":"checkout.session","mode":"payment","status":"complete","payment_status":"paid",
				"payment_intent":` + stripeCapturedIntent + `,"client_reference_id":"reference","currency":"gbp","amount_total":2440}`
		default:
			t.Fatal("unexpected provider path")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})
	charge := paymentgateways.Charge{ReturnURL: "http://localhost:8000/account/orders/1", Reference: "reference",
		Currency: "GBP", Cents: 2440, Label: "Ordine #1", ExpiresAt: time.Now().Add(time.Hour)}
	open, err := gateway.Create(t.Context(), charge)
	if err != nil || open.State != paymentgateways.Open || open.URL == "" || open.Cents != 2440 || open.Currency != charge.Currency {
		t.Fatalf("unexpected open result: %+v, %v", open, err)
	}
	paid, err := gateway.Inspect(context.Background(), open.ID)
	if err != nil || paid.State != paymentgateways.Paid || paid.Intent != "pi_fixture" || paid.Currency != charge.Currency || len(calls) != 3 {
		t.Fatalf("unexpected paid result: %+v, %v, %v", paid, err, calls)
	}
	if safeHostedURL("https://checkout.stripe.com.example.test/c/pay/cs_test_fixture", open.ID) ||
		safeHostedURL("https://checkout.stripe.com/c/pay/cs_test_another", open.ID) ||
		safeHostedURL("https://checkout.stripe.com/g/pay/cs_test_another", open.ID) {
		t.Fatal("accepted a URL not tied to the Checkout Session")
	}
}

func TestStripeHostedCheckoutUsesStoredLocale(t *testing.T) {
	for _, locale := range []string{"it", "en", "fr", "de", "es"} {
		t.Run(locale, func(t *testing.T) {
			gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
			gateway.checked.Store(true)
			gateway.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
				if err := r.ParseForm(); err != nil {
					t.Fatal(err)
				}
				if r.Form.Get("locale") != locale || r.Header.Get("Idempotency-Key") != "fixture" {
					t.Fatal("hosted Checkout did not keep the order locale and reference")
				}
				return testResponse(200, `{"id":"cs_test_fixture","object":"checkout.session","mode":"payment","status":"open",
					"payment_status":"unpaid","client_reference_id":"fixture","currency":"eur","amount_total":500,
					"url":"https://checkout.stripe.com/c/pay/cs_test_fixture"}`), nil
			})
			if _, err := gateway.Create(t.Context(), paymentgateways.Charge{ReturnURL: "http://localhost:8000/account/orders/1",
				Reference: "fixture", Currency: "EUR", Cents: 500, Locale: locale, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

const stripeCapturedIntent = `{"id":"pi_fixture","status":"succeeded","amount":2440,"amount_received":2440,"currency":"gbp",
	"latest_charge":{"id":"ch_fixture","paid":true,"amount_captured":2440,"currency":"gbp"}}`

func TestStripeRejectsPaidCheckoutWithoutMatchingCapture(t *testing.T) {
	gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
	gateway.checked.Store(true)
	for _, test := range []struct{ name, intent string }{
		{"identifier only", `"pi_fixture"`},
		{"uncaptured intent", strings.Replace(stripeCapturedIntent, `"status":"succeeded"`, `"status":"requires_capture"`, 1)},
		{"different amount received", strings.Replace(stripeCapturedIntent, `"amount_received":2440`, `"amount_received":1900`, 1)},
		{"different charge amount", strings.Replace(stripeCapturedIntent, `"amount_captured":2440`, `"amount_captured":1900`, 1)},
		{"charge declined", strings.Replace(stripeCapturedIntent, `"paid":true`, `"paid":false`, 1)},
		{"different charge currency", strings.Replace(stripeCapturedIntent, `"amount_captured":2440,"currency":"gbp"`, `"amount_captured":2440,"currency":"eur"`, 1)},
		{"charge from live mode", strings.Replace(stripeCapturedIntent, `"paid":true`, `"paid":true,"livemode":true`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			gateway.client.Transport = transportFunc(func(*http.Request) (*http.Response, error) {
				return testResponse(200, `{"id":"cs_test_fixture","object":"checkout.session","mode":"payment","status":"complete",
					"payment_status":"paid","payment_intent":`+test.intent+`,"currency":"gbp","amount_total":2440}`), nil
			})
			result, err := gateway.Inspect(t.Context(), "cs_test_fixture")
			if err == nil || result.State == paymentgateways.Paid || result.Intent != "" {
				t.Fatalf("accepted an inconsistent capture: %+v, %v", result, err)
			}
		})
	}
}

func TestStripeElementsUsesReturnURLAndExposesSecretOnlyOnElementsInspection(t *testing.T) {
	const publicKey = "pk_test_checkout_fixture"
	gateway := NewWithElements("acct_fixture", "sk_test_fixture", "whsec_fixture", publicKey)
	if gateway == nil || gateway.ElementsKey() != publicKey ||
		NewWithElements("acct_fixture", "sk_test_fixture", "whsec_fixture", "pk_live_checkout_fixture") != nil {
		t.Fatal("invalid environment validation for the publishable key")
	}
	const returnURL = "http://localhost:8000/en/account/orders/ORD-2026-000001"
	const secret = "cs_test_checkout_fixture_secret"
	gateway.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		payload := `{"id":"cs_test_fixture","object":"checkout.session","mode":"payment","status":"open","payment_status":"unpaid",
			"client_reference_id":"reference","currency":"eur","amount_total":2440,"ui_mode":"elements","client_secret":"` + secret + `"}`
		switch r.URL.Path {
		case "/v1/account":
			payload = `{"id":"acct_fixture"}`
		case "/v1/checkout/sessions":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Header.Get("Idempotency-Key") != "reference" || r.Form.Get("ui_mode") != "elements" ||
				r.Form.Get("return_url") != returnURL || r.Form.Has("success_url") || r.Form.Has("cancel_url") ||
				r.Form.Get("customer_email") != "checkout@example.test" || r.Form.Get("adaptive_pricing[enabled]") != "false" || r.Form.Get("locale") != "en" {
				t.Fatalf("unexpected Elements parameters: %v", r.Form)
			}
		case "/v1/checkout/sessions/cs_test_fixture":
		default:
			t.Fatalf("unexpected Stripe path: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})
	charge := paymentgateways.Charge{ReturnURL: returnURL, Reference: "reference", Currency: "EUR", Cents: 2440,
		Label: "Order #1", ExpiresAt: time.Now().Add(time.Hour), Presentation: paymentgateways.ElementsPresentation, Email: "checkout@example.test", Locale: "en"}
	created, err := gateway.Create(t.Context(), charge)
	if err != nil || created.State != paymentgateways.Open || created.Presentation != paymentgateways.ElementsPresentation || created.URL != "" {
		t.Fatalf("unexpected session: %+v, %v", created, err)
	}
	inspected, clientSecret, err := gateway.InspectElements(t.Context(), created.ID)
	if err != nil || clientSecret != secret || inspected != created {
		t.Fatalf("unexpected Elements inspection: %+v, %v", inspected, err)
	}
	snapshot, err := gateway.Inspect(t.Context(), created.ID)
	if err != nil || snapshot != created {
		t.Fatalf("ordinary inspection changed the normalized session: %+v, %v", snapshot, err)
	}
}

func TestStripeWebhookAuthenticatesExactPayloadAndTimestamp(t *testing.T) {
	gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
	now := time.Unix(1_800_000_000, 0)
	payload := []byte(`{"id":"evt_fixture","type":"checkout.session.completed","livemode":false,"data":{"object":{"id":"cs_test_fixture","client_reference_id":"known"}}}`)
	signature := func(body []byte, stamp time.Time) string {
		mac := hmac.New(sha256.New, []byte("whsec_fixture"))
		fmt.Fprintf(mac, "%d.", stamp.Unix())
		mac.Write(body)
		return fmt.Sprintf("t=%d,v1=%s", stamp.Unix(), hex.EncodeToString(mac.Sum(nil)))
	}
	event, err := gateway.Event(payload, signature(payload, now), now)
	if err != nil || event.Reference != "known" || event.SessionID != "cs_test_fixture" {
		t.Fatalf("unexpected webhook event: %+v, %v", event, err)
	}
	other := []byte(strings.Replace(string(payload), "{", `{"account":"acct_other",`, 1))
	if _, err := gateway.Event(other, signature(other, now), now); !errors.Is(err, paymentgateways.ErrInvalidEvent) {
		t.Fatal("accepted a signed event for another account")
	}
	modified := append(append([]byte{}, payload...), byte(10))
	if _, err := gateway.Event(modified, signature(payload, now), now); !errors.Is(err, paymentgateways.ErrInvalidEvent) {
		t.Fatal("accepted modified webhook payload")
	}
	if _, err := gateway.Event(payload, signature(payload, now.Add(-6*time.Minute)), now); !errors.Is(err, paymentgateways.ErrInvalidEvent) {
		t.Fatal("accepted webhook outside replay window")
	}
	refundBody := []byte(`{"id":"evt_refund","type":"charge.refunded","livemode":false,
		"data":{"object":{"id":"ch_fixture","payment_intent":"pi_fixture","metadata":{"retepromo_attempt":"known"}}}}`)
	refund, err := gateway.Event(refundBody, signature(refundBody, now), now)
	if err != nil || refund.IntentID != "pi_fixture" || refund.Reference != "known" || refund.SessionID != "" {
		t.Fatalf("unexpected refund webhook %+v, %v", refund, err)
	}
}

func TestStripeVerifyOnlyReadsAccount(t *testing.T) {
	for _, account := range []string{"acct_fixture", "acct_other"} {
		g := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
		calls := 0
		g.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "GET" || r.URL.Path != "/v1/account" {
				t.Fatal("unexpected operation")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"` + account + `"}`))}, nil
		})
		if (g.Verify(t.Context(), "") == nil) != (account == "acct_fixture") || calls != 1 {
			t.Fatal(account)
		}
	}
}
