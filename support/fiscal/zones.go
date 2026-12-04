package fiscal

import (
	"context"

	"go.laravel.com/db"
)

var (
	Zones         = db.Table("catalog_tax_zones")
	ZoneCountries = db.Table("catalog_tax_zone_countries")
	ZoneRules     = db.Table("catalog_tax_zone_rules")
)

type Zone struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Active      bool       `json:"active"`
	Revision    int64      `json:"revision"`
	Countries   []string   `json:"countries" db:"-"`
	Rules       []ZoneRule `json:"rules" db:"-"`
}

type ZoneRule struct {
	ClassID int64 `json:"class_id"`
	RateID  int64 `json:"rate_id"`
}

func Destinations(ctx context.Context, classID int64) ([]string, error) {
	activeRates := Rates.WhereEq("active", true).Select("id")
	zoneRules := ZoneRules.WhereEq("class_id", classID).WhereIn("rate_id", activeRates).Select("zone_id")
	activeZones := Zones.WhereEq("active", true).Select("id")
	regional := ZoneCountries.WhereIn("zone_id", zoneRules).WhereIn("zone_id", activeZones).Select("country")
	return Rules.WhereEq("class_id", classID).WhereIn("rate_id", activeRates).Select("country").
		Union(regional).OrderBy("country").Pluck[string](ctx, "country")
}

func ListZones(ctx context.Context) ([]Zone, error) {
	zones, err := Zones.OrderBy("name").Get[Zone](ctx)
	if err != nil || len(zones) == 0 {
		return zones, err
	}
	members, err := ZoneCountries.OrderBy("country").Get[struct {
		ZoneID  int64  `json:"zone_id"`
		Country string `json:"country"`
	}](ctx)
	if err != nil {
		return nil, err
	}
	rules, err := ZoneRules.OrderBy("class_id").Get[struct {
		ZoneID int64 `json:"zone_id"`
		ZoneRule
	}](ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Zone, len(zones))
	for i := range zones {
		zone := &zones[i]
		zone.Countries, zone.Rules = []string{}, []ZoneRule{}
		byID[zone.ID] = zone
	}
	for _, row := range members {
		zone := byID[row.ZoneID]
		zone.Countries = append(zone.Countries, row.Country)
	}
	for _, row := range rules {
		zone := byID[row.ZoneID]
		zone.Rules = append(zone.Rules, row.ZoneRule)
	}
	return zones, nil
}
