package taxes

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/customerfields"
	"app/support/fiscal"
)

type zoneInput struct {
	fiscal.RevisionInput
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Active      bool               `json:"active"`
	Revision    int64              `json:"revision"`
	Countries   []string           `json:"countries"`
	Rules       []fiscal.ZoneRule  `json:"rules"`
	RuleRates   map[string]*string `json:"rule_rates,omitempty"`
}

func StoreZone(r *web.Request) *web.Response { return saveZone(r, 0, nil) }

func UpdateZone(r *web.Request) *web.Response {
	id, err := r.PathInt("zone")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return saveZone(r, id, nil)
}

func DestroyZone(r *web.Request) *web.Response {
	id, err := r.PathInt("zone")
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	var input struct {
		fiscal.RevisionInput
		Revision int64 `json:"revision"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	return write(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		if err := checkZoneRevision(ctx, id, input.Revision); err != nil {
			return err
		}
		_, err := fiscal.Zones.WhereEq("id", id).Delete(ctx)
		return err
	})
}

func saveZone(r *web.Request, id int64, editor *entryEditor) *web.Response {
	var input zoneInput
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	if editor != nil && input.RuleRates != nil {
		input.Rules = nil
		for _, rawClass := range slices.Sorted(maps.Keys(input.RuleRates)) {
			rawRate := input.RuleRates[rawClass]
			if rawRate == nil || *rawRate == "" {
				continue
			}
			classID, _ := strconv.ParseInt(rawClass, 10, 64)
			rateID, _ := strconv.ParseInt(*rawRate, 10, 64)
			input.Rules = append(input.Rules, fiscal.ZoneRule{ClassID: classID, RateID: rateID})
		}
	}
	if invalid := input.validate(r); len(invalid) != 0 {
		return editor.failed(r, input, &web.InputError{Fields: invalid})
	}
	savedID := id
	err := writeFiscal(r, input.FiscalRevision, func(ctx context.Context, _ fiscal.Settings) error {
		if id != 0 {
			if err := checkZoneRevision(ctx, id, input.Revision); err != nil {
				return err
			}
		}
		if err := validateZoneReferences(ctx, id, input); err != nil {
			return err
		}
		values := db.Values{"name": input.Name, "description": input.Description, "active": input.Active}
		if id == 0 {
			var err error
			savedID, err = fiscal.Zones.InsertGetID(ctx, values)
			if err != nil {
				return err
			}
			return replaceZoneRules(ctx, savedID, input)
		}
		values["revision"] = input.Revision + 1
		if err := update(ctx, fiscal.Zones, id, values); err != nil {
			return err
		}
		return replaceZoneRules(ctx, id, input)
	})
	return editor.saved(r, savedID, input, err)
}

func (input *zoneInput) validate(ctx context.Context) validation.Errors {
	var invalid validation.Errors
	catalog.CheckText(ctx, &invalid, "name", input.Name, 80, true, false)
	catalog.CheckText(ctx, &invalid, "description", input.Description, 1000, false, true)
	if len(input.Countries) == 0 || len(input.Countries) > len(customerfields.Countries()) {
		invalid.Add("countries", lang.Get(ctx, "Choose at least one country for the zone."))
	}
	countries := make(map[string]bool)
	for i, country := range input.Countries {
		country = strings.ToUpper(strings.TrimSpace(country))
		if !fiscal.ValidCountry(country) || countries[country] {
			invalid.Add("countries", lang.Get(ctx, "Choose existing countries, each only once."))
			break
		}
		input.Countries[i], countries[country] = country, true
	}
	if len(input.Rules) > 100 {
		invalid.Add("rules", lang.Get(ctx, "A zone can contain up to 100 tax classes."))
	}
	classes := make(map[int64]bool)
	for _, rule := range input.Rules {
		if rule.ClassID < 1 || rule.RateID < 1 || classes[rule.ClassID] {
			invalid.Add("rules", lang.Get(ctx, "Choose a single rate for each tax class."))
			break
		}
		classes[rule.ClassID] = true
	}
	return invalid
}

func validateZoneReferences(ctx context.Context, id int64, input zoneInput) error {
	overlap, err := fiscal.ZoneCountries.WhereIn("country", input.Countries).
		Where("zone_id", "<>", id).OrderBy("country").Pluck[string](ctx, "country")
	if err != nil {
		return err
	}
	if len(overlap) > 0 {
		return catalog.Invalid("countries", fmt.Sprintf(lang.Get(ctx, "Countries already assigned to another zone: %s."), strings.Join(overlap, ", ")))
	}
	if len(input.Rules) == 0 {
		return nil
	}
	classIDs := make([]int64, 0, len(input.Rules))
	rateIDs := make(map[int64]bool, len(input.Rules))
	for _, rule := range input.Rules {
		classIDs = append(classIDs, rule.ClassID)
		rateIDs[rule.RateID] = true
	}
	classes, err := fiscal.Classes.WhereIn("id", classIDs).WhereEq("active", true).Count(ctx)
	if err != nil {
		return err
	}
	rates, err := fiscal.Rates.WhereIn("id", slices.Collect(maps.Keys(rateIDs))).WhereEq("active", true).Count(ctx)
	if err != nil {
		return err
	}
	if classes != len(classIDs) || rates != len(rateIDs) {
		return catalog.Invalid("rules", lang.Get(ctx, "Choose existing and active tax classes and rates."))
	}
	return nil
}

func checkZoneRevision(ctx context.Context, id, revision int64) error {
	current, err := fiscal.Zones.WhereEq("id", id).Value[int64](ctx, "revision")
	if err != nil {
		return err
	}
	if revision != current {
		return catalog.Invalid("revision", lang.Get(ctx, "The area has changed. Reopen the change and try again."))
	}
	return nil
}

func replaceZoneRules(ctx context.Context, id int64, input zoneInput) error {
	if _, err := fiscal.ZoneCountries.WhereEq("zone_id", id).Delete(ctx); err != nil {
		return err
	}
	if _, err := fiscal.ZoneRules.WhereEq("zone_id", id).Delete(ctx); err != nil {
		return err
	}
	members := make([]db.Values, 0, len(input.Countries))
	for _, country := range input.Countries {
		members = append(members, db.Values{"zone_id": id, "country": country})
	}
	if err := fiscal.ZoneCountries.Insert(ctx, members...); err != nil {
		return err
	}
	if len(input.Rules) == 0 {
		return nil
	}
	rules := make([]db.Values, 0, len(input.Rules))
	for _, rule := range input.Rules {
		rules = append(rules, db.Values{"zone_id": id, "class_id": rule.ClassID, "rate_id": rule.RateID})
	}
	return fiscal.ZoneRules.Insert(ctx, rules...)
}
