package taxes

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/pagination"
	"go.laravel.com/validation"
	"go.laravel.com/web"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"app/support/catalog"
	"app/support/checkout"
	"app/support/fiscal"
)

func Coverage(r *web.Request) *web.Response {
	input, err := r.Query[struct {
		Search string `json:"q"`
		All    bool   `json:"all"`
	}]()
	input.Search = strings.TrimSpace(input.Search)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "q", input.Search, 80, false, false)
	if err != nil || len(invalid) != 0 {
		return web.Abort(400)
	}
	view, err := db.TransactionValue(db.Writer(r), readTaxCatalog)
	if err != nil {
		return web.Fail(err)
	}
	type row struct {
		coverageRow
		CountryName string `json:"country_name"`
	}
	search := strings.ToLower(input.Search)
	filtered := []row{}
	names := display.Italian.Regions()
	for _, entry := range view.coverage {
		if !input.All && !entry.Enabled {
			continue
		}
		region, err := language.ParseRegion(entry.Country)
		name := entry.Country
		if err == nil {
			if label := names.Name(region); label != "" {
				name = label
			}
		}
		if !strings.Contains(strings.ToLower(name), search) && !strings.Contains(strings.ToLower(entry.Country), search) {
			continue
		}
		filtered = append(filtered, row{coverageRow: entry, CountryName: name})
	}
	slices.SortFunc(filtered, func(a, b row) int {
		if a.CountryName == b.CountryName {
			return strings.Compare(a.Country, b.Country)
		}
		return strings.Compare(a.CountryName, b.CountryName)
	})
	params := url.Values{}
	if input.All {
		params.Set("all", "true")
	}
	if input.Search != "" {
		params.Set("q", input.Search)
	}
	page := r.Page(20)
	start := min(page.Offset(), len(filtered))
	rows := pagination.New(filtered[start:min(start+page.Size, len(filtered))], len(filtered), page)
	if rows.CurrentPage() > rows.LastPage() {
		if rows.LastPage() > 1 {
			params.Set("page", strconv.Itoa(rows.LastPage()))
		}
		path := SettingsPath + "/coverage"
		if query := params.Encode(); query != "" {
			path += "?" + query
		}
		return web.Redirect(path)
	}
	return inertia.Render("Admin/Taxes/CoveragePage", inertia.Props{
		"rows": rows.Appends(params), "zones": view.zones, "filters": input,
	})
}

type coverageRow struct {
	Country     string `json:"country"`
	Enabled     bool   `json:"enabled"`
	ZoneID      *int64 `json:"zone_id"`
	DirectRules int    `json:"direct_rules"`
	ZoneRules   int    `json:"zone_rules"`
	Fallback    int    `json:"fallback"`
}

func taxCoverage(ctx context.Context, countries []string, rates []fiscal.Rate, classes []class, rules []destinationRule, zones []fiscal.Zone) ([]coverageRow, error) {
	allowed, err := checkout.AllowedCountries.OrderBy("country").Pluck[string](ctx, "country")
	if err != nil {
		return nil, err
	}
	activeRates := make(map[int64]bool, len(rates))
	for _, rate := range rates {
		activeRates[rate.ID] = rate.Active
	}
	activeClasses := make(map[int64]bool, len(classes))
	for _, class := range classes {
		if class.Active && activeRates[class.RateID] {
			activeClasses[class.ID] = true
		}
	}
	direct := make(map[string]map[int64]bool)
	for _, rule := range rules {
		if !activeClasses[rule.ClassID] || !activeRates[rule.RateID] {
			continue
		}
		if direct[rule.Country] == nil {
			direct[rule.Country] = make(map[int64]bool)
		}
		direct[rule.Country][rule.ClassID] = true
	}
	byCountry := make(map[string]*fiscal.Zone)
	for i := range zones {
		for _, country := range zones[i].Countries {
			byCountry[country] = &zones[i]
		}
	}
	rows := make([]coverageRow, 0, len(countries))
	for _, country := range countries {
		covered := direct[country]
		row := coverageRow{Country: country, Enabled: slices.Contains(allowed, country), DirectRules: len(covered)}
		if zone := byCountry[country]; zone != nil {
			row.ZoneID = &zone.ID
			if zone.Active {
				for _, rule := range zone.Rules {
					if !covered[rule.ClassID] && activeClasses[rule.ClassID] && activeRates[rule.RateID] {
						row.ZoneRules++
					}
				}
			}
		}
		row.Fallback = len(activeClasses) - row.DirectRules - row.ZoneRules
		rows = append(rows, row)
	}
	return rows, nil
}
