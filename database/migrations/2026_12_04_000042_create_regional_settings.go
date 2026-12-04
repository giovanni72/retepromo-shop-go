package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

func createRegionalSettings(ctx context.Context) error {
	if err := schema.Create(ctx, "store_regional_settings", func(t *schema.Blueprint) {
		t.ID()
		t.String("time_zone").Length(100)
		t.String("date_format").Length(3)
		t.BigInteger("revision").Default(0)
		t.Check("store_regional_settings_singleton", "id = 1")
		t.Check("store_regional_settings_format", "date_format IN ('dmy', 'ymd', 'mdy')")
	}); err != nil {
		return err
	}
	return db.Table("store_regional_settings").Insert(ctx, db.Values{"id": 1, "time_zone": "Europe/Rome", "date_format": "dmy"})
}
