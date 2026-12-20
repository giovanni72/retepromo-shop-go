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
