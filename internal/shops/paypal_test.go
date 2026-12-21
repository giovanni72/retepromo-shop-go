package shops

import (
	"app/internal/shopmodules"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestPayPalShopIsolation(t *testing.T) {
	n := Network{central: &url.URL{Scheme: "https"}, key: "first"}
	s := Store{ID: "one", Domain: "one.test", Modules: []string{shopmodules.PayPal}}
	k := shopmodules.TenantPayPal{Merchant: "merchant", Client: "client", Secret: "secret-value", Webhook: "hook", Mode: "live"}
	if n.savePayPal(&s, k) != nil {
		t.Fatal("save")
	}
	raw, _ := json.Marshal(s)
	if strings.Contains(string(raw), k.Secret) || strings.Contains(string(s.paypal), k.Secret) {
		t.Fatal("secret disclosed")
	}
	n.stores = map[string]Store{"one": s}
	if n.checkPayPalPeers(t.Context(), "two.test", "remote", k) == nil || n.checkPayPalPeers(t.Context(), "one.test", "remote", k) != nil {
		t.Fatal("remote merchant isolation")
	}
	if n.uniquePayPal(Store{ID: "two"}, &k) == nil {
		t.Fatal("duplicate account")
	}
	if n.uniquePayPal(s, &k) != nil {
		t.Fatal("rotation")
	}
	copy := s
	copy.ID = "other"
	if _, err := n.paypalKeys(copy); err == nil {
		t.Fatal("tenant isolation")
	}
	target := Network{key: "second", central: n.central}
	if err := n.rewrap(&s, &target, false); err != nil {
		t.Fatal(err)
	}
	if got, err := target.runtimePayPalKeys(s); err != nil || got != k {
		t.Fatal("restore")
	}
	target.central.Scheme = "http"
	if _, err := target.runtimePayPalKeys(s); err == nil {
		t.Fatal("live on HTTP")
	}
}

func TestPayPalSandboxTunnel(t *testing.T) {
	n := Network{central: &url.URL{Scheme: "http", Host: "localhost:8000"}, paypalSandboxTunnel: "one.localhost=test.trycloudflare.com"}
	const path = "/api/payments/payment-paypal/webhook"
	if n.paypalWebhook("one.localhost", "sandbox") != "https://test.trycloudflare.com"+path {
		t.Fatal("sandbox tunnel missing")
	}
	for _, tc := range [][2]string{{"two.localhost", "sandbox"}, {"one.localhost", "live"}} {
		if n.paypalWebhook(tc[0], tc[1]) != n.origin(tc[0])+path {
			t.Fatal("tunnel leaked", tc)
		}
	}
	n.stores = map[string]Store{"one.localhost": {Domain: "one.localhost"}}
	if n.Panel()[0].PayPalSandboxWebhook != n.paypalWebhook("one.localhost", "sandbox") {
		t.Fatal("dashboard webhook mismatch")
	}
	for _, host := range []string{"test.trycloudflare.com.attacker.test", "test.trycloudflare.com:443", "example.org@test.trycloudflare.com", "nested.test.trycloudflare.com", "test.trycloudflare.com/path", ""} {
		n.paypalSandboxTunnel = "one.localhost=" + host
		if n.sandboxWebhook("one.localhost") != "" {
			t.Fatal("unexpected tunnel", host)
		}
	}
	n.paypalSandboxTunnel = "one.localhost=test.trycloudflare.com"
	n.central.Host = "central.example"
	if n.paypalWebhook("one.localhost", "sandbox") != n.origin("one.localhost")+path {
		t.Fatal("non-local central")
	}
}
