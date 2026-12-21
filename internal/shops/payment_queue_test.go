package shops

import (
	"app/internal/shopmodules"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPaymentQueueScopeAndFencing(t *testing.T) {
	var q paymentQueue
	q.init()
	s := Store{Reference: "one", Domain: "one.test", Modules: []string{shopmodules.Stripe}}
	id := paymentIdentity{Actor: 1}
	now := time.Now()
	in := paymentInput{Revision: &s.Revision, Operation: "1234567890123456", Provider: shopmodules.Stripe, Stripe: &shopmodules.TenantStripe{Account: "acct_demo", Secret: "private"}}
	for range 2 {
		if _, e := q.submit(s, id, in, now); e != nil {
			t.Fatal(e)
		}
	}
	claims := q.claims(now)
	raw, _ := json.Marshal(claims)
	if len(claims) != 1 || strings.Contains(string(raw), "private") || strings.Contains(string(raw), "acct_demo") {
		t.Fatal("claim")
	}
	if !q.fence(claims[0].Digest) || q.claims(now)[0].Ticket == claims[0].Ticket {
		t.Fatal("old ticket")
	}
	if q.status(s, paymentIdentity{Actor: 2}, in.Operation) != "unknown" {
		t.Fatal("wrong owner")
	}
	in.Operation += "2"
	if _, e := q.submit(s, id, in, now); e == nil {
		t.Fatal("parallel proposal")
	}
	if len(q.claims(now.Add(3*time.Minute))) != 0 || len(q.jobs) != 0 {
		t.Fatal("expired")
	}
}
func TestPaymentRequestBoundary(t *testing.T) {
	n := Network{}
	n.connections.init()
	s := Store{Domain: "one.test", Modules: []string{shopmodules.Stripe}}
	for _, ok := range []bool{false, true} {
		site := &Instance{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 1 || body["password"] != "local" {
				t.Fatal("secret leaked")
			}
			w.Header().Set("X-Shop-Payment-Owner", "view")
			if ok {
				w.Header().Set("X-Shop-Payment-Owner", "confirmed")
			}
			json.NewEncoder(w).Encode(paymentIdentity{Actor: 1})
		})}
		r := httptest.NewRequest("POST", PaymentConnectionPath, strings.NewReader(`{"domain":"two.test","provider":"stripe","operation":"1234567890123456","revision":0,"stripe":{"secret":"private"},"password":"local"}`))
		w := httptest.NewRecorder()
		n.paymentRequest(w, r, s, site)
		if (w.Code == 202) != ok || strings.Contains(w.Body.String(), "private") {
			t.Fatal(w.Code)
		}
	}
	if n.connections.claims(time.Now())[0].Domain != s.Domain {
		t.Fatal("wrong domain")
	}
}

func TestPaymentPilotAndInstance(t *testing.T) {
	n := Network{paymentPilots: []string{"one.test"}, sites: map[string]*Instance{"one.test": {paymentBridge: "current"}}}
	j := paymentJob{claim: PaymentClaim{Domain: "one.test"}}
	j.bridge = "retired"
	if !n.ownerPayments("one.test") || n.ownerPayments("two.test") || n.currentPaymentInstance(&j) {
		t.Fatal("pilot isolation")
	}
	j.bridge = "current"
	n.paymentsDisabled = true
	if n.ownerPayments("one.test") || !n.currentPaymentInstance(&j) {
		t.Fatal("emergency disable")
	}
}

func TestSavedPaymentField(t *testing.T) {
	n := Network{key: "fixture"}
	s := Store{ID: "one"}
	stripe := shopmodules.TenantStripe{Account: "a", Secret: "s", Webhook: "w", Publishable: "p"}
	pp := shopmodules.TenantPayPal{Merchant: "m", Secret: "ps", Client: "c", Webhook: "pw"}
	if n.saveKeys(&s, stripe) != nil || n.savePayPal(&s, pp) != nil {
		t.Fatal("setup")
	}
	for provider, fields := range map[string]map[string]string{
		shopmodules.Stripe: {"account": "a", "secret": "s", "webhook": "w", "publishable": "p", "client": ""},
		shopmodules.PayPal: {"merchant": "m", "secret": "ps", "client": "c", "webhook": "pw", "account": ""},
	} {
		for field, want := range fields {
			if n.savedPaymentField(s, provider, field) != want {
				t.Fatal(provider, field)
			}
		}
	}
	s.ID = "two"
	if n.savedPaymentField(s, shopmodules.Stripe, "secret") != "" {
		t.Fatal("other shop")
	}
}
