package taxes

import (
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/catalog"
	"app/support/fiscal"
)

const SettingsPath = "/admin/settings/taxes"

type Directory string

const (
	Rates   Directory = "rates"
	Classes Directory = "classes"
	Zones   Directory = "zones"
)

var taxEntries = map[Directory]*db.Query{Rates: fiscal.Rates, Classes: fiscal.Classes, Zones: fiscal.Zones}

func (d Directory) path() string { return SettingsPath + "/" + string(d) }

type taxFilters struct {
	Search string `json:"q"`
	Status string `json:"status"`
	Page   int    `json:"page"`
}

func readTaxFilters(r *web.Request) (taxFilters, bool) {
	filters, err := r.Query[taxFilters]()
	filters.Search = strings.TrimSpace(filters.Search)
	var invalid validation.Errors
	catalog.CheckText(r, &invalid, "q", filters.Search, 120, false, false)
	valid := err == nil && len(invalid) == 0 && filters.Page >= 0 &&
		(filters.Status == "" || filters.Status == "active" || filters.Status == "inactive")
	return filters, valid
}

func (f taxFilters) params() url.Values {
	params := url.Values{}
	if f.Search != "" {
		params.Set("q", f.Search)
	}
	if f.Status != "" {
		params.Set("status", f.Status)
	}
	return params
}

func (f taxFilters) suffix() string {
	params := f.params()
	if f.Page > 1 {
		params.Set("page", strconv.Itoa(f.Page))
	}
	if query := params.Encode(); query != "" {
		return "?" + query
	}
	return ""
}

func (d Directory) Index(r *web.Request) *web.Response {
	filters, valid := readTaxFilters(r)
	if !valid {
		return web.Abort(400)
	}
	type row struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Active       bool   `json:"active"`
		BasisPoints  int64  `json:"basis_points"`
		RateName     string `json:"rate_name"`
		CountryCount int    `json:"country_count"`
		RuleCount    int    `json:"rule_count"`
	}
	query := taxEntries[d].Select("id", "name", "active")
	name, active, identifier := "name", "active", "id"
	switch d {
	case Rates:
		query = taxEntries[d].Select("id", "name", "active", "basis_points")
	case Classes:
		query = db.Table("catalog_tax_classes AS entries").Join("catalog_tax_rates AS rates", "rates.id", "=", "entries.rate_id").
			Select("entries.id", "entries.name", "entries.active", "rates.name AS rate_name", "rates.basis_points")
		name, active, identifier = "entries.name", "entries.active", "entries.id"
	case Zones:
		query = query.SelectRaw("(SELECT count(*) FROM catalog_tax_zone_countries WHERE zone_id = catalog_tax_zones.id) AS country_count").
			SelectRaw("(SELECT count(*) FROM catalog_tax_zone_rules WHERE zone_id = catalog_tax_zones.id) AS rule_count")
	}
	if filters.Search != "" {
		query = query.WhereRaw("strpos(lower("+name+"), lower(?)) > 0", filters.Search)
	}
	if filters.Status != "" {
		query = query.WhereEq(active, filters.Status == "active")
	}
	rows, err := query.OrderByRaw("lower(" + name + ")").OrderBy(identifier).Paginate[row](db.Writer(r), r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	if rows.CurrentPage() > rows.LastPage() {
		filters.Page = rows.LastPage()
		return web.Redirect(d.path() + filters.suffix())
	}
	return inertia.Render("Admin/Taxes/Directory", inertia.Props{
		"directory": d, "path": d.path(), "querySuffix": filters.suffix(), "filters": filters,
		"rows": rows.Appends(filters.params()), "notice": r.Session().Get("fiscal_notice"),
	})
}
