package shops

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"app/internal/mediaquota"
	"app/internal/shopmodules"
)

const (
	Monthly                  = "monthly"
	Annual                   = "annual"
	BundleMinimumCents int64 = 19900
	maxPlanAmount      int64 = 1<<53 - 1 // Exact integer range shared with the browser.
)

var (
	ErrPlan        = errors.New("condizioni del piano non valide")
	ErrPlanMinimum = errors.New("canone inferiore al minimo per configuratore e catalogo centrale")
	planKey        = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

type PlanTerms struct {
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Support     string                `json:"support"`
	TrialDays   int                   `json:"trialDays"`
	Rates       map[string]PlanRate   `json:"rates"`
	Modules     map[string]PlanModule `json:"modules"`
	Limits      map[string]PlanLimit  `json:"limits"`
	Packs       map[string]PlanPack   `json:"packs"`
	Features    map[string]bool       `json:"features"`
}

type PlanRate struct {
	Mode      string         `json:"mode"` // fixed, free, quote. Missing periods are disabled.
	Cents     int64          `json:"cents"`
	Promotion *PlanPromotion `json:"promotion,omitempty"`
}

type PlanPromotion struct {
	From    string `json:"from"`
	Until   string `json:"until"`
	Periods int    `json:"periods"`
	Cents   int64  `json:"cents"`
}

type PlanModule struct {
	Mode   string           `json:"mode"`
	Prices map[string]int64 `json:"prices,omitempty"`
}

type PlanLimit struct {
	Value          *int64 `json:"value"` // nil means unlimited.
	Blocking       bool   `json:"blocking"`
	WarningPercent int    `json:"warningPercent"`
}

type PlanPack struct {
	Resource string           `json:"resource"`
	Units    int64            `json:"units"`
	Prices   map[string]int64 `json:"prices"`
}

// Only register features here when their shop-side checks are available.
const KoalaImport = "koalaImport"

var planFeatureModules = map[string]string{KoalaImport: shopmodules.Koala}

func validAmount(n int64) bool { return n >= 0 && n <= maxPlanAmount }

func planDate(d string) bool {
	t, err := time.Parse(time.DateOnly, d)
	return err == nil && t.Year() > 0
}

func (p PlanTerms) validate() error {
	if strings.TrimSpace(p.Name) == "" || len([]rune(p.Name)) > 160 || strings.ContainsAny(p.Name, "\r\n\x00") || len([]rune(p.Support)) > 500 || p.TrialDays < 0 || p.TrialDays > 36500 || len(p.Rates) == 0 {
		return ErrPlan
	}
	for period, rate := range p.Rates {
		if period != Monthly && period != Annual {
			return ErrPlan
		}
		switch rate.Mode {
		case "free", "quote":
			if rate.Cents != 0 || rate.Promotion != nil {
				return ErrPlan
			}
		case "fixed":
			if !validAmount(rate.Cents) || rate.Cents == 0 {
				return ErrPlan
			}
		default:
			return ErrPlan
		}
		if a := rate.Promotion; a != nil && (!planDate(a.From) || !planDate(a.Until) || a.From > a.Until || a.Periods < 1 || !validAmount(a.Cents) || a.Cents >= rate.Cents) {
			return ErrPlan
		}
	}
	validPrices := func(prices map[string]int64) bool {
		if len(prices) != len(p.Rates) {
			return false
		}
		for period, n := range prices {
			if _, ok := p.Rates[period]; !ok || !validAmount(n) {
				return false
			}
		}
		return true
	}
	if !shopmodules.ValidSelection(slices.Collect(maps.Keys(p.Modules)), nil) {
		return ErrPlan
	}
	for _, m := range p.Modules {
		switch m.Mode {
		case "included", "excluded":
			if len(m.Prices) > 0 {
				return ErrPlan
			}
		case "extra":
			if !validPrices(m.Prices) {
				return ErrPlan
			}
		default:
			return ErrPlan
		}
	}
	for id, l := range p.Limits {
		if id != "products" && id != "admins" && id != "mediaMiB" || l.WarningPercent < 0 || l.WarningPercent > 100 {
			return ErrPlan
		}
		if l.Value != nil && (*l.Value <= 0 || !validAmount(*l.Value) || id == "mediaMiB" && *l.Value > mediaquota.MaxMiB) {
			return ErrPlan
		}
	}
	for id, b := range p.Packs {
		if !planKey.MatchString(id) || p.Limits[b.Resource].Value == nil || b.Units <= 0 || !validAmount(b.Units) || !validPrices(b.Prices) {
			return ErrPlan
		}
	}
	for id := range p.Features {
		if _, ok := planFeatureModules[id]; !ok {
			return ErrPlan
		}
	}
	return nil
}

type PlanSelection struct {
	Period       string               `json:"period"`
	Starts       string               `json:"starts"`
	BaseCents    *int64               `json:"baseCents,omitempty"`
	TotalCents   *int64               `json:"totalCents,omitempty"`
	Modules      map[string]bool      `json:"modules,omitempty"`
	ModulePrices map[string]int64     `json:"modulePrices,omitempty"`
	Packs        map[string]int64     `json:"packs,omitempty"`
	PackPrices   map[string]int64     `json:"packPrices,omitempty"`
	Limits       map[string]PlanLimit `json:"limits,omitempty"`
	Features     map[string]bool      `json:"features,omitempty"`
}

type PlanQuote struct {
	Included        []string             `json:"included"`
	Limits          map[string]PlanLimit `json:"limits"`
	Features        map[string]bool      `json:"features"`
	ExtrasCents     int64                `json:"extrasCents"`
	CalculatedCents int64                `json:"calculatedCents"`
	TotalCents      int64                `json:"totalCents"`
	RenewalCents    int64                `json:"renewalCents"`
	PromoPeriods    int                  `json:"promoPeriods"`
	MinimumCents    int64                `json:"minimumCents"`
}

func planSum(base, unit, count int64) (int64, error) {
	if !validAmount(base) || !validAmount(unit) || count <= 0 || !validAmount(count) || unit > (maxPlanAmount-base)/count {
		return 0, ErrPlan
	}
	return base + unit*count, nil
}

// Quote uses the confirmed start date, including during retries and renewals.
func (p PlanTerms) Quote(s PlanSelection, minimum int64) (PlanQuote, error) {
	var q PlanQuote
	if err := p.validate(); err != nil {
		return q, err
	}
	r, ok := p.Rates[s.Period]
	if !ok || !planDate(s.Starts) || minimum < BundleMinimumCents || minimum > maxPlanAmount/12 || s.BaseCents != nil && s.TotalCents != nil {
		return q, ErrPlan
	}
	if r.Mode == "quote" && s.BaseCents == nil && s.TotalCents == nil {
		return q, ErrPlan
	}
	if !shopmodules.ValidSelection(slices.Collect(maps.Keys(s.Modules)), nil) {
		return q, ErrPlan
	}
	enabled := map[string]bool{}
	for _, d := range shopmodules.Builtins() {
		m := p.Modules[d.ID]
		on, changed := s.Modules[d.ID]
		if !changed {
			on = m.Mode == "included"
		}
		if !on {
			continue
		}
		enabled[d.ID] = true
		q.Included = append(q.Included, d.ID)
		price, custom := s.ModulePrices[d.ID]
		if !custom {
			if m.Mode == "extra" {
				price = m.Prices[s.Period]
			} else if m.Mode != "included" {
				return q, fmt.Errorf("%w: specificare il prezzo per %s", ErrPlan, d.Label)
			}
		}
		var err error
		q.ExtrasCents, err = planSum(q.ExtrasCents, price, 1)
		if err != nil {
			return q, err
		}
	}
	for id := range s.ModulePrices {
		if !enabled[id] {
			return q, ErrPlan
		}
	}
	q.Limits = map[string]PlanLimit{}
	maps.Copy(q.Limits, p.Limits)
	q.Features = map[string]bool{}
	maps.Copy(q.Features, p.Features)
	maps.Copy(q.Features, s.Features)
	for id, on := range q.Features {
		dep, known := planFeatureModules[id]
		if !known {
			return q, ErrPlan
		}
		if on && dep != "" && !enabled[dep] {
			if s.Features[id] || p.Modules[dep].Mode != "included" {
				return q, ErrPlan
			}
			delete(q.Features, id)
		}
	}
	for id, count := range s.Packs {
		b, ok := p.Packs[id]
		if !ok {
			return q, ErrPlan
		}
		price, custom := s.PackPrices[id]
		if !custom {
			price = b.Prices[s.Period]
		}
		var err error
		q.ExtrasCents, err = planSum(q.ExtrasCents, price, count)
		if err != nil {
			return q, err
		}
		l := q.Limits[b.Resource]
		v, err := planSum(*l.Value, b.Units, count)
		if err != nil {
			return q, err
		}
		l.Value = &v
		q.Limits[b.Resource] = l
	}
	for id := range s.PackPrices {
		if s.Packs[id] <= 0 {
			return q, ErrPlan
		}
	}
	maps.Copy(q.Limits, s.Limits)
	p.Limits = q.Limits
	p.Packs = nil
	if err := p.validate(); err != nil {
		return q, err
	}
	base := r.Cents
	if s.BaseCents != nil {
		base = *s.BaseCents
	}
	regular, err := planSum(base, q.ExtrasCents, 1)
	if err != nil {
		return q, err
	}
	q.CalculatedCents = regular
	q.RenewalCents = regular
	if a := r.Promotion; a != nil && s.Starts >= a.From && s.Starts <= a.Until && s.BaseCents == nil {
		q.CalculatedCents = a.Cents + q.ExtrasCents
		if s.TotalCents == nil {
			q.PromoPeriods = a.Periods
		}
	}
	q.TotalCents = q.CalculatedCents
	if s.TotalCents != nil {
		if !validAmount(*s.TotalCents) {
			return q, ErrPlan
		}
		q.TotalCents = *s.TotalCents
		q.RenewalCents = q.TotalCents
	}
	if enabled[shopmodules.Configurator] && enabled[shopmodules.CentralCatalog] {
		q.MinimumCents = periodMinimum(minimum, s.Period)
		if q.TotalCents < q.MinimumCents || q.RenewalCents < q.MinimumCents {
			return q, ErrPlanMinimum
		}
	}
	return q, nil
}

func (p PlanTerms) publishable(minimum int64) error {
	if err := p.validate(); err != nil {
		return err
	}
	for feature, dep := range planFeatureModules {
		if p.Features[feature] && dep != "" && p.Modules[dep].Mode != "included" {
			return ErrPlan
		}
	}
	if p.Modules[shopmodules.Configurator].Mode != "included" || p.Modules[shopmodules.CentralCatalog].Mode != "included" {
		return nil
	}
	for period, r := range p.Rates {
		floor := periodMinimum(minimum, period)
		if r.Mode != "quote" && (r.Cents < floor || r.Promotion != nil && r.Promotion.Cents < floor) {
			return ErrPlanMinimum
		}
	}
	return nil
}

func periodMinimum(monthly int64, period string) int64 {
	if period == Annual {
		return monthly * 12
	}
	return monthly
}

// InitialPlanDrafts returns fresh editable examples. Loading them never publishes a plan.
func InitialPlanDrafts() map[string]PlanDraft {
	draft := func(name string, position int, monthly, products, gib, admins int64, modules ...string) PlanDraft {
		media := gib * 1024
		p := PlanTerms{Name: name, TrialDays: 30,
			Rates: map[string]PlanRate{Monthly: {Mode: "fixed", Cents: monthly}, Annual: {Mode: "fixed", Cents: monthly * 10}},
			Limits: map[string]PlanLimit{
				"products": {Value: &products, Blocking: true, WarningPercent: 90},
				"admins":   {Value: &admins, Blocking: true, WarningPercent: 90},
				"mediaMiB": {Value: &media, Blocking: true, WarningPercent: 90},
			},
			Modules: map[string]PlanModule{shopmodules.Stripe: {Mode: "included"}, shopmodules.PayPal: {Mode: "included"}},
		}
		for _, id := range modules {
			p.Modules[id] = PlanModule{Mode: "included"}
		}
		return PlanDraft{Terms: p, Position: position}
	}
	return map[string]PlanDraft{
		"start":    draft("Start", 1, 2900, 2000, 5, 2),
		"pro":      draft("Pro", 2, 9900, 20000, 20, 5, shopmodules.Configurator),
		"business": draft("Business", 3, 24900, 100000, 50, 15, shopmodules.Configurator, shopmodules.CentralCatalog),
	}
}
