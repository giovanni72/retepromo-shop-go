package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"app/support/paymentgateways"
)

type testPaymentGateway struct {
	paymentgateways.Gateway
	charge    paymentgateways.Charge
	signature string
	localized bool
}

func (*testPaymentGateway) Scope() string { return "acct_fixture:test" }

func (g *testPaymentGateway) SupportsCheckoutLocale() bool { return g.localized }

func (g *testPaymentGateway) Create(_ context.Context, charge paymentgateways.Charge) (paymentgateways.Session, error) {
	g.charge = charge
	return paymentgateways.Session{ID: "checkout", Reference: charge.Reference, Currency: charge.Currency, Cents: charge.Cents}, nil
}

func (g *testPaymentGateway) Event(_ []byte, signature string, _ time.Time) (paymentgateways.Event, error) {
	g.signature = signature
	return paymentgateways.Event{}, paymentgateways.ErrInvalidEvent
}

func TestPaymentModuleRequiresTokenAndBoundAccount(t *testing.T) {
	gateway := &testPaymentGateway{}
	token := strings.Repeat("a", 64)
	health := Health{Policy: Policy{Scope: "acct_fixture:test", Currency: "EUR", Minimum: 50, Maximum: 9999}}
	handler := paymentHandler(token, health, gateway)
	charge := paymentgateways.Charge{Reference: "checkout-b42", Currency: "EUR", Cents: 1500}
	input, err := json.Marshal(paymentRequest{Action: "create", Charge: charge})
	if err != nil {
		t.Fatal(err)
	}
	send := func(token, scope string, payload []byte) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, "/payment", bytes.NewReader(payload))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set(scopeHeader, scope)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	if response := send("wrong", health.Policy.Scope, input); response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong module token: %d", response.Code)
	}
	if response := send(token, "acct_elsewhere:test", input); response.Code != http.StatusConflict || gateway.charge.Reference != "" {
		t.Fatalf("wrong provider account: %d", response.Code)
	}
	response := send(token, health.Policy.Scope, input)
	var result paymentResponse
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil ||
		result.Session.Reference != charge.Reference || gateway.charge != charge {
		t.Fatalf("payment request did not keep its identity: %d %+v", response.Code, result)
	}
	gateway.charge = paymentgateways.Charge{}
	outsidePolicy := []byte(`{"Action":"create","Charge":{"Currency":"GBP","Cents":1500}}`)
	if response := send(token, health.Policy.Scope, outsidePolicy); response.Code != http.StatusBadRequest || gateway.charge.Currency != "" {
		t.Fatalf("the module forwarded a charge outside its policy: %d", response.Code)
	}
	localized := []byte(`{"Action":"create","Charge":{"Currency":"EUR","Cents":1500,"Locale":"en"}}`)
	if response := send(token, health.Policy.Scope, localized); response.Code != http.StatusBadRequest || gateway.charge.Currency != "" {
		t.Fatalf("the module forwarded a localized charge without support: %d", response.Code)
	}
	event := []byte(`{"Action":"event","Signature":"bad-signature"}`)
	if response := send(token, health.Policy.Scope, event); response.Code != http.StatusUnprocessableEntity || gateway.signature != "bad-signature" {
		t.Fatalf("webhook rejection did not survive RPC: %d", response.Code)
	}
}

func TestPaymentClientUsesRegisteredCurrencyRanges(t *testing.T) {
	const scope = "acct_fixture:test"
	legacy := Policy{Scope: scope, Currency: "EUR", Minimum: 50, Maximum: 9999}
	multi := Policy{Scope: scope, AmountLimits: map[string]paymentgateways.AmountRange{
		"EUR": {Minimum: 50, Maximum: 9999}, "GBP": {Minimum: 30, Maximum: 9999},
	}}
	for _, invalid := range []Policy{
		{Scope: scope, Currency: "EUR", Minimum: 50, Maximum: 9999, AmountLimits: multi.AmountLimits},
		{Scope: scope, AmountLimits: map[string]paymentgateways.AmountRange{}},
		{Scope: scope, AmountLimits: map[string]paymentgateways.AmountRange{"gbp": {Minimum: 30, Maximum: 40}}},
		{Scope: scope, AmountLimits: map[string]paymentgateways.AmountRange{"GBP": {Minimum: 30, Maximum: 29}}},
	} {
		if invalid.Valid() {
			t.Fatalf("accepted invalid limits: %+v", invalid)
		}
	}
	for _, test := range []struct {
		name, currency string
		policy         Policy
		minimum        int64
		localized      bool
	}{{"legacy", "EUR", legacy, 50, false}, {"multicurrency", "GBP", multi, 30, true}} {
		t.Run(test.name, func(t *testing.T) {
			root, err := os.MkdirTemp("/tmp", "rp-policy-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(root) })
			entry := Entry{ID: Stripe, Version: "1.0.0", Digest: strings.Repeat("a", 64),
				Settings: &Binding{Path: root + "/stripe.env", Digest: strings.Repeat("b", 64), Policy: test.policy}, Enabled: true}
			if err := Save(root, []Entry{entry}); err != nil {
				t.Fatal(err)
			}
			if err := EnsureToken(root, Stripe); err != nil {
				t.Fatal(err)
			}
			entries, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			client, err := NewPaymentClient(root, entries[0])
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			end := make(chan error, 1)
			go func() {
				end <- ServePayment(ctx, Socket(root, Stripe), client.token, client.expect, &testPaymentGateway{localized: test.localized})
			}()
			t.Cleanup(func() {
				cancel()
				if err := <-end; err != nil {
					t.Error(err)
				}
			})
			for deadline := time.Now().Add(3 * time.Second); client.Ready(ctx) != nil; {
				if time.Now().After(deadline) {
					t.Fatal("payment module did not become ready")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if client.Allows(test.currency, test.minimum-1) || client.Allows(test.currency, 10000) || client.Allows("JPY", 500) ||
				!client.SupportsCurrency(test.currency) || client.SupportsCurrency("JPY") ||
				client.Allows("GBP", 40) != (test.name == "multicurrency") {
				t.Fatal("the client's amount limits differ from the bound module")
			}
			if client.SupportsCheckoutLocale() != test.localized {
				t.Fatal("the client's locale support differs from the module")
			}
			charge := paymentgateways.Charge{Currency: test.currency, Cents: test.minimum, Reference: "checkout"}
			if test.localized {
				charge.Locale = "en"
			}
			session, err := client.Create(ctx, charge)
			if err != nil || session.Currency != charge.Currency || session.Cents != charge.Cents {
				t.Fatalf("payment RPC did not preserve amount and currency: %+v, %v", session, err)
			}
			if test.name == "multicurrency" {
				entry.Settings.Policy = legacy
				stale, err := NewPaymentClient(root, entry)
				if err != nil {
					t.Fatal(err)
				}
				if !errors.Is(stale.Ready(ctx), ErrUnavailable) {
					t.Fatal("a policy that differs from the registry was reported healthy")
				}
			}
		})
	}
}
