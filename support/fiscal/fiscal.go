package fiscal

import (
	"context"
	"math"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/catalog"
	"app/support/customerfields"
)

const (
	Inclusive = "inclusive"
	Exclusive = "exclusive"
)

var (
	SettingsTable = db.Table("catalog_tax_settings")
	Rates         = db.Table("catalog_tax_rates")
	Classes       = db.Table("catalog_tax_classes")
	Rules         = db.Table("catalog_tax_rules")
)

type Settings struct {
	Country        string `json:"country"`
	Currency       string `json:"currency"`
	PriceMode      string `json:"price_mode"`
	PriceDisplay   string `json:"price_display"`
	DefaultClassID *int64 `json:"default_class_id"`
	Revision       int64  `json:"revision"`
	ChargeClasses
}

type RevisionInput struct {
	FiscalRevision *int64 `json:"fiscal_revision"`
}

func (s Settings) CheckRevision(ctx context.Context, revision *int64) error {
	if revision == nil || *revision != s.Revision {
		return catalog.Invalid("fiscal_revision", lang.Get(ctx, "Tax settings changed. Reload the page before saving."))
	}
	return nil
}

func Load(ctx context.Context) (Settings, error) {
	return SettingsTable.Find[Settings](ctx, 1)
}

// Writers use the singleton to serialize changes to the price convention and tax references.
func Lock(ctx context.Context) (Settings, error) {
	return SettingsTable.LockForUpdate().Find[Settings](ctx, 1)
}

func ValidCountry(country string) bool {
	return slices.Contains(customerfields.Countries(), country)
}

type Rate struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BasisPoints int64  `json:"basis_points"`
	Active      bool   `json:"active"`
}

type Tariff struct {
	Country     string `json:"country"`
	Currency    string `json:"currency"`
	RateName    string `json:"rate_name"`
	BasisPoints int64  `json:"basis_points"`
	PriceMode   string `json:"price_mode"`
	ZoneName    string `json:"zone_name,omitempty"`
}

func Resolve(ctx context.Context, classID int64, country string) (Tariff, error) {
	if country == "" {
		return resolve(ctx, classID, nil)
	}
	return resolve(ctx, classID, &country)
}

func ResolveBase(ctx context.Context, classID int64) (Tariff, error) {
	country := ""
	return resolve(ctx, classID, &country)
}

func resolve(ctx context.Context, classID int64, country *string) (Tariff, error) {
	return db.Table("catalog_tax_settings AS s").
		CrossJoin("catalog_tax_classes AS c").WhereEq("c.id", classID).
		Join("catalog_tax_rates AS base", "base.id", "=", "c.rate_id").
		LeftJoinOn("catalog_tax_rules AS rule", func(join *db.Query) *db.Query {
			return join.WhereColumn("rule.class_id", "=", "c.id").
				WhereRaw("rule.country = coalesce(?, s.country)", country)
		}).
		LeftJoinOn("catalog_tax_rates AS destination", func(join *db.Query) *db.Query {
			return join.WhereColumn("destination.id", "=", "rule.rate_id").WhereEq("destination.active", true)
		}).
		LeftJoinOn("catalog_tax_zone_countries AS member", func(join *db.Query) *db.Query {
			return join.WhereRaw("member.country = coalesce(?, s.country)", country)
		}).
		LeftJoinOn("catalog_tax_zones AS zone", func(join *db.Query) *db.Query {
			return join.WhereColumn("zone.id", "=", "member.zone_id").WhereEq("zone.active", true)
		}).
		LeftJoinOn("catalog_tax_zone_rules AS regional_rule", func(join *db.Query) *db.Query {
			return join.WhereColumn("regional_rule.zone_id", "=", "zone.id").WhereColumn("regional_rule.class_id", "=", "c.id")
		}).
		LeftJoinOn("catalog_tax_rates AS regional", func(join *db.Query) *db.Query {
			return join.WhereColumn("regional.id", "=", "regional_rule.rate_id").WhereEq("regional.active", true)
		}).
		WhereEq("s.id", 1).WhereEq("c.active", true).WhereEq("base.active", true).
		Select("s.price_mode", "s.currency").
		SelectRaw("coalesce(?, s.country) AS country", country).
		SelectRaw("coalesce(destination.name, regional.name, base.name) AS rate_name, coalesce(destination.basis_points, regional.basis_points, base.basis_points) AS basis_points").
		SelectRaw("CASE WHEN destination.id IS NULL AND regional.id IS NOT NULL THEN zone.name ELSE '' END AS zone_name").
		First[Tariff](ctx)
}

type Totals struct {
	Net   int64 `json:"net"`
	Tax   int64 `json:"tax"`
	Gross int64 `json:"gross"`
}

// CheckedLine verifies the extended price and the actual tax before adding it.
func (t Tariff) CheckedLine(unit int64, quantity int) (Totals, bool) {
	if unit < 0 || quantity <= 0 || unit > math.MaxInt64/int64(quantity) {
		return Totals{}, false
	}
	amount := unit * int64(quantity)
	if t.PriceMode == Inclusive {
		return t.Line(unit, quantity), true
	}
	tax := roundedRatio(amount, t.BasisPoints, 10000)
	if tax > math.MaxInt64-amount {
		return Totals{}, false
	}
	return Totals{Net: amount, Tax: tax, Gross: amount + tax}, true
}

// Line rounds once on the line total. The quotient keeps multiplication within int64 for catalog-sized inputs.
func (t Tariff) Line(unit int64, quantity int) Totals {
	amount := unit * int64(quantity)
	if t.PriceMode == Inclusive {
		net := roundedRatio(amount, 10000, 10000+t.BasisPoints)
		return Totals{Net: net, Tax: amount - net, Gross: amount}
	}
	tax := roundedRatio(amount, t.BasisPoints, 10000)
	return Totals{Net: amount, Tax: tax, Gross: amount + tax}
}

func roundedRatio(value, numerator, denominator int64) int64 {
	return value/denominator*numerator + ((value%denominator)*numerator+denominator/2)/denominator
}
