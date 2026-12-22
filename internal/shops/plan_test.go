package shops

import (
	"errors"
	"strings"
	"testing"

	"app/internal/shopmodules"
)

func proTerms() PlanTerms {
	return PlanTerms{Name: "Pro", TrialDays: 30,
		Rates:   map[string]PlanRate{Monthly: {Mode: "fixed", Cents: 9900}, Annual: {Mode: "fixed", Cents: 99000}},
		Modules: map[string]PlanModule{shopmodules.Configurator: {Mode: "included"}, shopmodules.CentralCatalog: {Mode: "extra", Prices: map[string]int64{Monthly: 10000, Annual: 139800}}},
	}
}

func TestPlanMinimum(t *testing.T) {
	p := proTerms()
	s := PlanSelection{Period: Monthly, Starts: "2026-12-22", Modules: map[string]bool{shopmodules.CentralCatalog: true}}
	for _, period := range []string{Monthly, Annual} {
		s.Period = period
		min := BundleMinimumCents
		if period == Annual {
			min *= 12
		}
		s.TotalCents = nil
		q, err := p.Quote(s, BundleMinimumCents)
		if err != nil || q.TotalCents != min || q.MinimumCents != min {
			t.Fatal(err, q)
		}
		for _, price := range []int64{0, min - 1, min} {
			s.TotalCents = &price
			q, err = p.Quote(s, BundleMinimumCents)
			if price < min && !errors.Is(err, ErrPlanMinimum) || price == min && (err != nil || q.TotalCents != min) {
				t.Fatal(price, q, err)
			}
		}
	}
	s.Modules[shopmodules.Configurator] = false
	if q, err := p.Quote(s, BundleMinimumCents); err != nil || q.MinimumCents != 0 {
		t.Fatal(q, err)
	}
}

func TestPlanRejectsCentralSource(t *testing.T) {
	for _, mode := range []string{"included", "extra", "excluded"} {
		p := proTerms()
		p.Modules[shopmodules.Koala] = PlanModule{Mode: mode}
		if !errors.Is(p.validate(), ErrPlan) {
			t.Fatal(mode)
		}
	}
	for _, s := range []PlanSelection{
		{Modules: map[string]bool{shopmodules.Koala: true}, ModulePrices: map[string]int64{shopmodules.Koala: 0}},
		{ModulePrices: map[string]int64{shopmodules.Koala: 100}},
		{Features: map[string]bool{"koalaImport": false}},
		{Features: map[string]bool{"koalaImport": true}},
	} {
		s.Period, s.Starts = Monthly, "2026-12-22"
		if _, err := proTerms().Quote(s, BundleMinimumCents); !errors.Is(err, ErrPlan) {
			t.Fatal(s, err)
		}
	}
}

func TestPlanPromotionAndOverrides(t *testing.T) {
	p := proTerms()
	p.Rates[Monthly] = PlanRate{Mode: "fixed", Cents: 9900, Promotion: &PlanPromotion{From: "2026-12-01", Until: "2026-12-22", Periods: 2, Cents: 8900}}
	s := PlanSelection{Period: Monthly, Starts: "2026-12-22"}
	q, err := p.Quote(s, BundleMinimumCents)
	if err != nil || q.TotalCents != 8900 || q.RenewalCents != 9900 || q.PromoPeriods != 2 {
		t.Fatal(q, err)
	}
	s.Modules = map[string]bool{shopmodules.CentralCatalog: true}
	if _, err = p.Quote(s, BundleMinimumCents); !errors.Is(err, ErrPlanMinimum) {
		t.Fatal(err)
	}
	s.Starts = "2026-12-23"
	if q, err = p.Quote(s, BundleMinimumCents); err != nil || q.TotalCents != 19900 || q.PromoPeriods != 0 {
		t.Fatal(q, err)
	}
	base := int64(24900)
	s.BaseCents = &base
	s.ModulePrices = map[string]int64{shopmodules.CentralCatalog: 0}
	if q, err = p.Quote(s, BundleMinimumCents); err != nil || q.TotalCents != 24900 || q.ExtrasCents != 0 {
		t.Fatal(q, err)
	}
}

func TestPlanPacksAndInvalidInputs(t *testing.T) {
	p := proTerms()
	n := int64(5)
	p.Limits = map[string]PlanLimit{"admins": {Value: &n}}
	p.Packs = map[string]PlanPack{"staff": {Resource: "admins", Units: 5, Prices: map[string]int64{Monthly: 500, Annual: 5000}}}
	s := PlanSelection{Period: Monthly, Starts: "2026-12-22", Packs: map[string]int64{"staff": 2}, Modules: map[string]bool{shopmodules.Configurator: true}}
	q, err := p.Quote(s, BundleMinimumCents)
	if err != nil || q.TotalCents != 10900 || *q.Limits["admins"].Value != 15 || n != 5 || len(q.Included) != 1 {
		t.Fatal(q, err)
	}
	for _, bad := range []PlanSelection{
		{Period: "weekly", Starts: s.Starts},
		{Period: Monthly, Starts: s.Starts, Packs: map[string]int64{"staff": maxPlanAmount}},
		{Period: Monthly, Starts: s.Starts, Modules: map[string]bool{"unknown": true}},
		{Period: Monthly, Starts: s.Starts, ModulePrices: map[string]int64{shopmodules.Configurator: -1}},
	} {
		if _, err := p.Quote(bad, BundleMinimumCents); !errors.Is(err, ErrPlan) {
			t.Fatal(bad, err)
		}
	}
}

func TestPlanInitialDrafts(t *testing.T) {
	drafts := InitialPlanDrafts()
	for code, cents := range map[string]int64{"start": 2900, "pro": 9900, "business": 24900} {
		p := drafts[code].Terms
		if err := p.publishable(BundleMinimumCents); err != nil {
			t.Fatal(err)
		}
		for period, factor := range map[string]int64{Monthly: 1, Annual: 10} {
			q, err := p.Quote(PlanSelection{Period: period, Starts: "2026-12-22"}, BundleMinimumCents)
			if err != nil || q.TotalCents != cents*factor {
				t.Fatal(code, q, err)
			}
		}
	}
	p := drafts["business"].Terms
	p.Rates[Monthly] = PlanRate{Mode: "fixed", Cents: 24900, Promotion: &PlanPromotion{From: "2026-12-01", Until: "2026-12-31", Periods: 1, Cents: 19899}}
	if !errors.Is(p.publishable(BundleMinimumCents), ErrPlanMinimum) {
		t.Fatal("promozione sotto soglia")
	}
}

func TestPlanPublishRequiresAssignableDefaults(t *testing.T) {
	for _, change := range []func(*PlanTerms){
		func(p *PlanTerms) { p.TrialDays = 36501 },
		func(p *PlanTerms) { p.Name = "Pro\nPlus" },
		func(p *PlanTerms) { p.Support = strings.Repeat("a", 501) },
		func(p *PlanTerms) { p.Features = map[string]bool{"koalaImport": true} },
	} {
		p := proTerms()
		change(&p)
		if !errors.Is(p.publishable(BundleMinimumCents), ErrPlan) {
			t.Fatal("piano con condizioni iniziali non assegnabili", p.Name)
		}
	}
}
