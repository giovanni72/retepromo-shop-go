package offerpricing

import (
	"errors"
	"testing"
)

func TestNet(t *testing.T) {
	for _, tt := range []struct {
		method, cost, list, amount string
		want                       int64
		below                      bool
	}{
		{"markup", "10", "20", "30", 1300, false},
		{"discount", "10", "20", "10", 1800, false},
		{"fixed", "10", "20", "9.99", 999, true},
		{"markup", "1.004", "", "100", 201, false},
		{"markup", "1.005", "", "0", 101, false},
		{"markup", "10.001", "", "0", 1000, true},
	} {
		result, err := Resolve(Item{Cost: tt.cost, List: tt.list}, []Rule{{"store", "", tt.method, []Step{{1, tt.amount}}}})
		if err != nil || result.Tiers[0].Cents != tt.want || result.BelowCost != tt.below {
			t.Fatalf("%+v => %v %v", tt, result, err)
		}
	}
}
func TestPrecedence(t *testing.T) {
	item := Item{"s", "b", "c", "p", "v", "10", "20"}
	rules := []Rule{}
	for i, target := range []string{"v", "v", "p", "c", "b", "s", ""} {
		rules = append(rules, Rule{priority[i], target, "fixed", []Step{{1, "20"}, {10, "18"}}})
	}
	for i := range rules {
		result, err := Resolve(item, rules[i:])
		if err != nil || result.Scope != priority[i] || Unit(result.Tiers, 9, 0) != 2000 || Unit(result.Tiers, 10, 0) != 1800 {
			t.Fatal(i, result, err)
		}
	}
	rules[0].Steps = []Step{{1, "24"}}
	result, err := Resolve(item, rules)
	if err != nil || Unit(result.Tiers, 100, 0) != 2400 {
		t.Fatal("lower-priority break leaked")
	}
}
func TestPendingAndInvalid(t *testing.T) {
	item := Item{Cost: "10"}
	r := Rule{"store", "", "discount", []Step{{1, "10"}}}
	if _, err := Resolve(item, []Rule{r}); !errors.Is(err, ErrPending) {
		t.Fatal(err)
	}
	for _, steps := range [][]Step{nil, {{2, "10"}}, {{1, "-2"}}, {{1, "10"}, {1, "20"}}, {{1, "100"}}, {{1, "1e2"}}, {{1, "1/3"}}} {
		r.Steps = steps
		if !errors.Is(r.Validate(), ErrRule) {
			t.Fatal(steps)
		}
	}
}

func TestInclusiveUnderCost(t *testing.T) {
	result, err := resolve(Item{Cost: "10.005"}, []Rule{{"store", "", "markup", []Step{{1, "30"}, {25, "0"}}}}, 2200)
	if err != nil || result.Tiers[0].Cents != 1587 || result.Tiers[1].Cents != 1221 || result.BelowCost {
		t.Fatalf("inclusive %+v %v", result, err)
	}
	if unsafeSchedule("10.005", 2200, result.Tiers) || !unsafeSchedule("10.01", 2200, result.Tiers) {
		t.Fatal("cost comparison must include VAT and every tier")
	}
}

func TestApprovalFollowsLiveSchedule(t *testing.T) {
	old := Proposal{State: "review", Revision: 2, Signature: "previous"}
	old.Tiers.V = []Tier{{1, 314}, {10, 293}}
	old.Proposed.V = []Tier{{1, 366}, {10, 342}}
	next := Proposal{Revision: 3, Signature: "current"}
	safe := Result{Tiers: old.Tiers.V}
	for _, state := range []string{"review", "pending", "below", "applied"} {
		old.State = state
		if !old.stillApproved(314, safe, next) {
			t.Errorf("redundant approval after %s", state)
		}
	}
	for _, tiers := range [][]Tier{nil, {{1, 314}}, {{1, 314}, {10, 292}}, {{1, 314}, {11, 293}}, old.Proposed.V} {
		if old.stillApproved(314, Result{Tiers: tiers}, next) {
			t.Error("changed schedule accepted", tiers)
		}
	}
	if old.stillApproved(0, safe, next) || old.stillApproved(315, safe, next) {
		t.Fatal("base mismatch")
	}
	below := Result{Tiers: old.Tiers.V, BelowCost: true}
	if old.stillApproved(314, below, next) {
		t.Fatal("reused below-cost exception")
	}
	next.Revision = old.Revision
	if old.stillApproved(314, below, next) {
		t.Fatal("ignored signature")
	}
	next.Signature = old.Signature
	if !old.stillApproved(314, below, next) {
		t.Fatal("lost explicit approval")
	}
	old.State = "below"
	if old.stillApproved(314, below, next) {
		t.Fatal("unapproved exception")
	}
	old.RuleScope = "legacy"
	if old.stillApproved(314, safe, next) {
		t.Fatal("manual price superseded")
	}
}
