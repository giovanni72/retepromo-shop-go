package stripe

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"app/support/paymentgateways"
)

func TestStripeExpirationReconcilesPaymentAlreadyCompleted(t *testing.T) {
	gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
	gateway.checked.Store(true)
	var expired, retrieved int
	gateway.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/checkout/sessions/cs_test_fixture/expire":
			if r.Header.Get("Idempotency-Key") != "expire-fixture" {
				t.Fatal("expiration must reuse its provider idempotency key")
			}
			expired++
			return testResponse(400, `{"error":{"code":"checkout_session_not_open"}}`), nil
		case r.Method == http.MethodGet && r.URL.Path == "/v1/checkout/sessions/cs_test_fixture":
			if r.URL.Query().Get("expand[]") != "payment_intent.latest_charge" {
				t.Fatal("the expiration fallback must retrieve the captured Charge")
			}
			retrieved++
			return testResponse(200, `{"id":"cs_test_fixture","object":"checkout.session","mode":"payment","status":"complete",
				"payment_status":"paid","payment_intent":`+stripeCapturedIntent+`,"client_reference_id":"fixture","currency":"gbp","amount_total":2440}`), nil
		default:
			t.Fatal("unexpected Stripe request")
			return nil, nil
		}
	})
	observed, err := gateway.Expire(t.Context(), "cs_test_fixture", "fixture")
	if err != nil || observed.State != paymentgateways.Paid || expired != 1 || retrieved != 1 {
		t.Fatalf("unexpected result %+v, %v", observed, err)
	}
}

func TestStripeRefundUsesKnownIntentAmountAndIdempotencyKey(t *testing.T) {
	gateway := New("acct_fixture", "sk_test_fixture", "whsec_fixture")
	gateway.checked.Store(true)
	gateway.client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/refunds":
			if r.URL.Query().Get("payment_intent") != "pi_fixture" {
				t.Fatal("refund discovery must be scoped to its PaymentIntent")
			}
			return testResponse(200, `{"object":"list","has_more":false,"data":[]}`), nil
		case r.Method == http.MethodPost && r.URL.Path == "/v1/refunds":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("payment_intent") != "pi_fixture" || r.Form.Get("amount") != "2440" ||
				r.Header.Get("Idempotency-Key") != "refund-fixture" {
				t.Fatal("refund request lacks the exact captured amount or stable identity")
			}
			return testResponse(200, `{"id":"re_fixture","object":"refund","payment_intent":"pi_fixture",
				"amount":2440,"currency":"eur","status":"requires_action"}`), nil
		case r.Method == http.MethodGet && r.URL.Path == "/v1/refunds/re_fixture":
			return testResponse(200, `{"id":"re_fixture","object":"refund","payment_intent":"pi_fixture",
				"amount":2440,"currency":"eur","status":"succeeded"}`), nil
		default:
			t.Fatal("unexpected Stripe refund request")
			return nil, nil
		}
	})
	list, err := gateway.ListRefunds(t.Context(), "pi_fixture")
	if err != nil || list.More || len(list.Items) != 0 {
		t.Fatalf("unexpected discovery result %+v, %v", list, err)
	}
	pending, err := gateway.CreateRefund(t.Context(), "pi_fixture", 2440, "EUR", "refund-fixture")
	if err != nil || pending.State != paymentgateways.RefundPending {
		t.Fatalf("unexpected refund result %+v, %v", pending, err)
	}
	confirmed, err := gateway.InspectRefund(t.Context(), pending.ID)
	if err != nil || confirmed.State != paymentgateways.RefundSucceeded || confirmed.IntentID != "pi_fixture" ||
		confirmed.Currency != "EUR" || confirmed.Cents != 2440 {
		t.Fatalf("unexpected verified refund %+v, %v", confirmed, err)
	}
}

func testResponse(status int, payload string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(payload))}
}
