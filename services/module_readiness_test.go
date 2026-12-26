package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/support/paymentgateways"
)

func TestCheckoutHidesAnUnavailableOptionalPaymentModule(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-payment-readiness-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	lease, err := shopmodules.Init(root)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	entry := shopmodules.Entry{ID: shopmodules.Stripe, Version: "1.0.0", Digest: strings.Repeat("a", 64), Enabled: true,
		Settings: &shopmodules.Binding{Path: filepath.Join(root, "stripe.env"), Digest: strings.Repeat("b", 64),
			Policy: shopmodules.Policy{Scope: "fixture:test", Currency: "EUR", Minimum: 50, Maximum: 100000}}}
	if err := shopmodules.Save(root, []shopmodules.Entry{entry}); err != nil {
		t.Fatal(err)
	}
	if err := shopmodules.EnsureToken(root, entry.ID); err != nil {
		t.Fatal(err)
	}
	client, err := shopmodules.NewPaymentClient(root, entry)
	if err != nil {
		t.Fatal(err)
	}
	s := Services{moduleRoot: root, moduleEntries: []shopmodules.Entry{entry},
		PaymentGateways: map[string]paymentgateways.Gateway{entry.ID: client}}
	if s.CheckoutGateway(t.Context(), entry.ID) != nil || s.ModulesReady(t.Context()) {
		t.Fatal("the unavailable required module was offered or did not block readiness")
	}
	if err := shopmodules.SetRequired(root, releaseagent.ModuleReadinessChange{
		ID: entry.ID, Digest: entry.Digest, Installation: entry.InstallationID(), Required: new(false),
	}); err != nil {
		t.Fatal(err)
	}
	if s.CheckoutGateway(t.Context(), entry.ID) != nil || !s.ModulesReady(t.Context()) {
		t.Fatal("the unavailable optional payment module was offered or blocked readiness")
	}
	if s.PaymentGateways[entry.ID] != client {
		t.Fatal("webhook and retry code lost the configured provider")
	}
}

func TestUnavailableSharedModuleIsNotOfferedOrAssignable(t *testing.T) {
	s := Services{moduleEntries: []shopmodules.Entry{{ID: shopmodules.CentralCatalog, Enabled: true, Version: "1.0.0"}}}
	if s.CanShare(t.Context(), shopmodules.CentralCatalog) || len(s.AvailableModules(t.Context())) != 0 {
		t.Fatal("connettore assente")
	}
}

func TestOfflineAIOnlyDisablesInference(t *testing.T) {
	s := Services{moduleEntries: []shopmodules.Entry{{ID: shopmodules.Assistant, Enabled: true}}}
	if !s.ModulesReady(t.Context()) || s.AIReady(t.Context()) || s.CanShare(t.Context(), shopmodules.Assistant) {
		t.Fatal("unavailable AI must not disable the central app or be offered")
	}
}
