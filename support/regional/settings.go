package regional

import (
	"context"
	"time"
	_ "time/tzdata"

	"go.laravel.com/db"
)

var SettingsTable = db.Table("store_regional_settings")

var timeZones = db.Table("pg_timezone_names").
	WhereRaw("name = 'UTC' OR name ~ '^(Africa|America|Antarctica|Arctic|Asia|Atlantic|Australia|Europe|Indian|Pacific)/'")

type Settings struct {
	TimeZone   string `json:"time_zone"`
	DateFormat string `json:"date_format"`
	Revision   int64  `json:"revision"`
}

func Load(ctx context.Context) (Settings, error) {
	return SettingsTable.Find[Settings](ctx, 1)
}

func TimeZones(ctx context.Context) ([]string, error) {
	zones, err := timeZones.OrderBy("name").Pluck[string](ctx, "name")
	if err != nil {
		return nil, err
	}
	available := make([]string, 0, len(zones))
	for _, name := range zones {
		if _, err := time.LoadLocation(name); err == nil {
			available = append(available, name)
		}
	}
	return available, nil
}

func ValidTimeZone(ctx context.Context, name string) (bool, error) {
	if name == "" || len(name) > 100 {
		return false, nil
	}
	if _, err := time.LoadLocation(name); err != nil {
		return false, nil
	}
	return timeZones.WhereEq("name", name).Exists(ctx)
}

func ValidDateFormat(format string) bool {
	return format == "dmy" || format == "ymd" || format == "mdy"
}
