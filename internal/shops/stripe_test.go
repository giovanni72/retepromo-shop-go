package shops

import (
	"net/url"
	"testing"

	"app/internal/shopmodules"
)

func TestSavedStripeKeysRequireHTTPSAndOriginalShop(t *testing.T) {
	n := Network{central: &url.URL{Scheme: "https"}, key: "test-key"}
	shop := Store{ID: "first", Modules: []string{shopmodules.Stripe}}
	live := shopmodules.TenantStripe{Secret: "sk_live_" + "fixture"}
	if err := n.saveKeys(&shop, live); err != nil {
		t.Fatal(err)
	}
	if got, err := n.runtimeStripeKeys(shop); err != nil || got != live {
		t.Fatal("credenziali non recuperate su HTTPS")
	}
	n.central.Scheme = "http"
	if _, err := n.runtimeStripeKeys(shop); err != ErrStripe {
		t.Fatal("avvio live su HTTP")
	}
	if err := n.checkKeys(shop, nil); err != ErrStripe {
		t.Fatal("riattivazione live su HTTP")
	}
	n.central.Scheme = "https"
	shop.ID = "second"
	if _, err := n.runtimeStripeKeys(shop); err != ErrStripe {
		t.Fatal("chiavi recuperate da un altro negozio")
	}
}

func TestStripeIsolationAcrossDisabledShops(t *testing.T) {
	n := Network{central: &url.URL{Scheme: "https"}, key: "test-key"}
	first := Store{ID: "first"}
	second := Store{ID: "second", Modules: []string{shopmodules.Stripe}}
	original := shopmodules.TenantStripe{Account: "first", Secret: "first", Webhook: "first", Publishable: "first"}
	if err := n.saveKeys(&first, original); err != nil {
		t.Fatal(err)
	}
	n.stores = map[string]Store{"first.test": first}
	if n.uniqueStripe(Store{ID: "disabled"}, &original) != ErrStripe {
		t.Fatal("ripristino credenziali duplicate")
	}
	other := shopmodules.TenantStripe{Account: "second", Secret: "second", Webhook: "second"}
	if err := n.checkKeys(second, &other); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		copy := other
		field := []*string{&copy.Account, &copy.Secret, &copy.Webhook, &copy.Publishable}[i]
		*field = "first"
		if err := n.checkKeys(second, &copy); err != ErrStripe {
			t.Fatalf("credenziale condivisa accettata, campo %d", i)
		}
	}
}

func TestPaymentGrantsWithoutCredentials(t *testing.T) {
	n := Network{}
	s := Store{Modules: []string{shopmodules.Stripe, shopmodules.PayPal}}
	if n.checkKeys(s, nil) != nil || n.checkPayPal(s, nil) != nil || s.StripeConfigured || s.PayPalConfigured {
		t.Fatal("assegnazione senza chiavi")
	}
	s.Modules = nil
	if n.checkKeys(s, &shopmodules.TenantStripe{}) == nil || n.checkPayPal(s, &shopmodules.TenantPayPal{}) == nil {
		t.Fatal("provider revocato")
	}
	if n.assistedPaymentSetup(t.Context(), s) {
		t.Fatal("assenza data interpretata come allestimento")
	}
}

func TestPaymentReplacementRequiresOwnerConfirmation(t *testing.T) {
	n := Network{key: "fixture"}
	s := Store{ID: "one"}
	stripe := shopmodules.TenantStripe{Account: "acct_one", Secret: "sk_test_fixture"}
	pp := shopmodules.TenantPayPal{Merchant: "one", Mode: "sandbox"}
	if n.saveKeys(&s, stripe) != nil || n.savePayPal(&s, pp) != nil {
		t.Fatal("setup")
	}
	stripe.Secret = "sk_live_fixture"
	pp.Merchant = "other"
	for _, c := range []ModuleChange{{Stripe: &stripe}, {PayPal: &pp}} {
		if n.confirmReplacement(s, c) != ErrConfirmAccount {
			t.Fatal("central change")
		}
		c.owner = &paymentJob{}
		if n.confirmReplacement(s, c) != ErrConfirmAccount {
			t.Fatal("silent change")
		}
		c.owner.ConfirmChange = true
		if n.confirmReplacement(s, c) != nil {
			t.Fatal("confirmed change")
		}
	}
}
