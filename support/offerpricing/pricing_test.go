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
