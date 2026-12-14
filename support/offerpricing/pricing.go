// Package offerpricing calculates net retail schedules from decimal supplier
// amounts. Only approved selling prices may cross the storefront boundary.
package offerpricing

import (
	"errors"
	"math/big"
	"regexp"
	"slices"
)

type Step struct {
	Minimum int64  `json:"minimum"`
	Amount  string `json:"amount"`
}
type Rule struct {
	Scope  string `json:"scope"`
	Target string `json:"target"`
	Method string `json:"method"`
	Steps  []Step `json:"steps"`
}
type Item struct {
	Supplier, Brand, Category, Product, Variant string
	Cost, List                                  string
}
type Tier struct {
	Minimum int64 `json:"minimum"`
	Cents   int64 `json:"cents"`
}
type Result struct {
	Scope     string `json:"scope"`
	Tiers     []Tier `json:"tiers"`
	BelowCost bool   `json:"below_cost"`
}

var ErrPending = errors.New("manca il prezzo di riferimento o una regola applicabile")
var ErrRule = errors.New("regola di prezzo non valida")
var decimal = regexp.MustCompile(`^[0-9]{1,14}([.][0-9]{1,12})?$`)
var priority = []string{"manual", "variant", "product", "category", "brand", "supplier", "store"}

func parse(s string) (*big.Rat, bool) {
	if !decimal.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

func (r Rule) Validate() error {
	if !slices.Contains(priority, r.Scope) || len(r.Target) > 96 || (r.Scope == "store") != (r.Target == "") || len(r.Steps) == 0 || len(r.Steps) > 100 || r.Steps[0].Minimum != 1 {
		return ErrRule
	}
	if r.Scope == "manual" && r.Method != "fixed" {
		return ErrRule
	}
	var previous int64
	for _, step := range r.Steps {
		if step.Minimum <= previous || step.Minimum > 999999 {
			return ErrRule
		}
		previous = step.Minimum
		n, ok := parse(step.Amount)
		if !ok {
			return ErrRule
		}
		switch r.Method {
		case "markup":
		case "discount":
			if n.Cmp(big.NewRat(100, 1)) >= 0 {
				return ErrRule
			}
		case "fixed":
			if n.Sign() <= 0 {
				return ErrRule
			}
		default:
			return ErrRule
		}
	}
	return nil
}

// Resolve selects one entire rule. Lower priority quantity breaks never
// override a more specific product or variant price.
func Resolve(item Item, rules []Rule) (Result, error) {
	return resolve(item, rules, 0)
}
func resolve(item Item, rules []Rule, rate int64) (Result, error) {
	targets := []string{item.Variant, item.Variant, item.Product, item.Category, item.Brand, item.Supplier, ""}
	for i, scope := range priority {
		var selected *Rule
		for j := range rules {
			r := &rules[j]
			if r.Scope != scope || r.Target != targets[i] || (scope != "store" && targets[i] == "") {
				continue
			}
			if selected != nil {
				return Result{}, ErrRule
			}
			selected = r
		}
		if selected != nil {
			return calculate(item, *selected, rate)
		}
	}
	return Result{}, ErrPending
}

func calculate(item Item, r Rule, rate int64) (Result, error) {
	if err := r.Validate(); err != nil {
		return Result{}, err
	}
	cost, ok := parse(item.Cost)
	if !ok {
		return Result{}, ErrPending
	}
	list, hasList := parse(item.List)
	out := Result{Scope: r.Scope}
	for _, step := range r.Steps {
		n, _ := parse(step.Amount)
		switch r.Method {
		case "markup":
			n.Mul(cost, n.Add(n, big.NewRat(100, 1)))
		case "discount":
			if !hasList {
				return Result{}, ErrPending
			}
			n.Mul(list, n.Sub(big.NewRat(100, 1), n))
		case "fixed":
			n.Mul(n, big.NewRat(100, 1))
		}
		// Gross-mode stores include the base tax before the only rounding step.
		factor := big.NewRat(10000+rate, 10000)
		n.Mul(n, factor)
		n.Add(n, big.NewRat(1, 2))
		cents := new(big.Int).Quo(n.Num(), n.Denom())
		if !cents.IsInt64() || cents.Sign() <= 0 || cents.Int64() > 999999999999 {
			return Result{}, ErrPending
		}
		if big.NewRat(cents.Int64(), 100).Cmp(new(big.Rat).Mul(cost, factor)) < 0 {
			out.BelowCost = true
		}
		out.Tiers = append(out.Tiers, Tier{step.Minimum, cents.Int64()})
	}
	return out, nil
}

func Unit(tiers []Tier, quantity int64, base int64) int64 {
	for _, tier := range tiers {
		if tier.Minimum > quantity {
			break
		}
		base = tier.Cents
	}
	return base
}

func unsafeSchedule(cost string, rate int64, tiers []Tier) bool {
	minimum, ok := parse(cost)
	if !ok {
		return true
	}
	minimum.Mul(minimum, big.NewRat(10000+rate, 100))
	for _, t := range tiers {
		if big.NewRat(t.Cents, 1).Cmp(minimum) < 0 {
			return true
		}
	}
	return false
}
