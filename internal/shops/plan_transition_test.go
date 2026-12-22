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
	s := Store{Modules: []string{shopmodules.Stripe, shopmodules.Koala}, Contract: Contract{Subscription: &Subscription{Quote: PlanQuote{Features: map[string]bool{KoalaImport: false}}}}}
	site := &Instance{Matches: func(_ context.Context, modules []string, running bool) bool { return len(modules) == 0 && !running }}
	if !verifiedRuntime(ctx, site, s, false) || verifiedRuntime(ctx, site, s, true) {
		t.Fatal("preparazione e avvio devono essere distinti")
	}
	if !slices.Contains(s.Modules, shopmodules.Koala) {
		t.Fatal("inclusione del modulo persa")
	}
	s.Contract.Subscription.Quote.Features[KoalaImport] = true
	if verifiedRuntime(ctx, site, s, false) {
		t.Fatal("modulo richiesto assente nel processo")
	}
	n := Network{moduleRoot: t.TempDir()}
	s.Modules = []string{shopmodules.Koala}
	if err := n.checkPackages(ctx, s); !errors.Is(err, ErrPlanRuntime) {
		t.Fatal("pacchetto mancante", err)
	}
	site.Available = func() bool { return false }
	site.Matches = func(context.Context, []string, bool) bool { return true }
	if verifiedRuntime(ctx, site, s, true) {
		t.Fatal("processo fermo accettato")
	}
}

func TestPlanFeatureRequiresKoala(t *testing.T) {
	terms := proTerms()
	selection := PlanSelection{Period: Monthly, Starts: "2026-12-22", Features: map[string]bool{KoalaImport: true}}
	if _, err := terms.Quote(selection, BundleMinimumCents); !errors.Is(err, ErrPlan) {
		t.Fatal(err)
	}
	terms.Modules[shopmodules.Koala] = PlanModule{Mode: "included"}
	terms.Features = map[string]bool{KoalaImport: false}
	q, err := terms.Quote(selection, BundleMinimumCents)
	if err != nil || !q.Features[KoalaImport] || terms.Features[KoalaImport] {
		t.Fatal(q, err)
	}
}
