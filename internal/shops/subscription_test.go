package shops

import (
	"errors"
	"testing"

	"app/internal/shopmodules"
)

func TestSubscriptionCalendar(t *testing.T) {
	for _, c := range []struct {
		start, period, end string
		count              int
	}{
		{"2028-01-31", Monthly, "2028-02-29", 1},
		{"2028-01-31", Monthly, "2028-03-30", 2},
		{"2028-02-29", Annual, "2029-02-28", 1},
		{"2026-12-01", Monthly, "2026-12-31", 1},
	} {
		if got := termEnd(c.start, c.period, c.count); got != c.end {
			t.Fatal(c, got)
		}
	}
}

func TestSubscriptionTrialAndPromotion(t *testing.T) {
	p := proTerms()
	p.Rates[Monthly] = PlanRate{Mode: "fixed", Cents: 9900, Promotion: &PlanPromotion{From: "2028-02-01", Until: "2028-02-29", Periods: 1, Cents: 7900}}
	sub, err := quoteOffer(p, Offer{TrialDays: 2, Selection: PlanSelection{Period: Monthly, Starts: "2028-02-28"}}, BundleMinimumCents)
	if err != nil || sub.Offer.Ends != "2028-02-29" {
		t.Fatal(sub, err)
	}
	c := Contract{Trial: true, Subscription: &sub, Ends: sub.Offer.Ends}
	c, err = renewSubscription(c, 1, BundleMinimumCents)
	if err != nil || c.Trial || c.Subscription.Quote.TotalCents != 7900 || c.Ends != "2028-03-31" {
		t.Fatal(c, err)
	}
	c, err = renewSubscription(c, 1, BundleMinimumCents)
	if err != nil || c.Subscription.Quote.TotalCents != 9900 || c.Ends != "2028-04-30" {
		t.Fatal(c, err)
	}
}

func TestSubscriptionCustomization(t *testing.T) {
	p := InitialPlanDrafts()["pro"].Terms
	quota := int64(35 * 1024)
	s := PlanSelection{Period: Monthly, Starts: "2027-01-31", Modules: map[string]bool{shopmodules.PayPal: false, shopmodules.CentralCatalog: true}, ModulePrices: map[string]int64{shopmodules.CentralCatalog: 10000}, Limits: map[string]PlanLimit{"mediaMiB": {Value: &quota, Blocking: true}}}
	offer := Offer{Selection: s}
	sub, err := quoteOffer(p, offer, BundleMinimumCents)
	if err != nil || sub.Quote.TotalCents != 19900 || !sameModules(sub.Quote.Included, []string{shopmodules.Configurator, shopmodules.CentralCatalog, shopmodules.Stripe}) || *sub.Quote.Limits["mediaMiB"].Value != quota {
		t.Fatal(sub, err)
	}
	base := int64(8900)
	offer.Selection.BaseCents = &base
	if _, err = quoteOffer(p, offer, BundleMinimumCents); !errors.Is(err, ErrPlanMinimum) {
		t.Fatal(err)
	}
	offer.Selection.BaseCents = nil
	total := int64(19900)
	offer.Selection.TotalCents = &total
	sub, err = quoteOffer(p, offer, BundleMinimumCents)
	if err != nil || sub.Quote.TotalCents != 19900 || *p.Limits["mediaMiB"].Value != 20480 {
		t.Fatal(sub, err)
	}
}

func TestScheduledSubscriptionBoundary(t *testing.T) {
	n := Network{}
	s := Store{Contract: Contract{Version: 4, QuotaMiB: 10, Pending: &ScheduledContract{ID: "test", Next: Contract{Starts: "2028-03-01", QuotaMiB: 35, Subscription: &Subscription{}}}}}
	apply := ContractChange{Action: "apply"}
	if _, err := n.changeSubscription(t.Context(), s, Contract{}, apply, 1, "2028-02-29"); !errors.Is(err, ErrPendingPlan) {
		t.Fatal(err)
	}
	c, err := n.changeSubscription(t.Context(), s, Contract{}, apply, 1, "2028-03-01")
	if err != nil || c.QuotaMiB != 35 || c.Pending != nil || c.Version != 4 {
		t.Fatal(c, err)
	}
	for _, today := range []string{"2028-02-29", "2028-03-01", "2028-03-02"} {
		c, err = n.changeSubscription(t.Context(), s, Contract{}, ContractChange{Action: "cancel"}, 1, today)
		if err != nil || c.QuotaMiB != 10 || c.Pending != nil {
			t.Fatal(c, err)
		}
	}
}
