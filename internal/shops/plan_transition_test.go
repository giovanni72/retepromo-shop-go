package shops

import (
	"context"
	"errors"
	"slices"
	"testing"

	"app/internal/shopmodules"
)

func TestPlanRuntimeRequiresMatchingCapabilities(t *testing.T) {
	ctx := t.Context()
	s := Store{Modules: []string{shopmodules.Stripe, shopmodules.Koala}, Contract: Contract{Subscription: &Subscription{Quote: PlanQuote{Features: map[string]bool{"koalaImport": false}}}}}
	site := &Instance{Matches: func(_ context.Context, modules []string, running bool) bool { return len(modules) == 0 && !running }}
	if !verifiedRuntime(ctx, site, s, false) || verifiedRuntime(ctx, site, s, true) {
		t.Fatal("preparazione e avvio devono essere distinti")
	}
	if !slices.Contains(s.Modules, shopmodules.Koala) {
		t.Fatal("inclusione del modulo persa")
	}
	s.Contract.Subscription.Quote.Features["koalaImport"] = true
	if !verifiedRuntime(ctx, site, s, false) {
		t.Fatal("vecchia assegnazione Koala attiva")
	}
	s.Modules = []string{shopmodules.Configurator}
	if verifiedRuntime(ctx, site, s, false) {
		t.Fatal("modulo richiesto assente nel processo")
	}
	n := Network{moduleRoot: t.TempDir()}

	if err := n.checkPackages(ctx, s); !errors.Is(err, ErrPlanRuntime) {
		t.Fatal("pacchetto mancante", err)
	}
	site.Available = func() bool { return false }
	site.Matches = func(context.Context, []string, bool) bool { return true }
	if verifiedRuntime(ctx, site, s, true) {
		t.Fatal("processo fermo accettato")
	}
}
