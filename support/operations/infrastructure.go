package operations

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/database/migrations"
)

type Status string

const (
	OK        Status = "ok"
	Attention Status = "attention"
	Error     Status = "error"
)

type Check struct {
	Label   string `json:"label"`
	Status  Status `json:"status"`
	Message string `json:"message"`
}

func Blocked(checks []Check) bool {
	for _, check := range checks {
		if check.Status == Error {
			return true
		}
	}
	return false
}

func Infrastructure(ctx context.Context) []Check {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	writer := db.From(ctx).Writer()
	if _, err := writer.Exec(ctx, "SELECT 1"); err != nil {
		return []Check{{"Database", Error, lang.Get(ctx, "Database connection unavailable.")}}
	}
	return []Check{{"Database", OK, lang.Get(ctx, "Connection successful.")}, schema(ctx, writer)}
}

func schema(ctx context.Context, writer *db.DB) Check {
	label := lang.Get(ctx, "Database schema")
	status, err := (db.Migrator{DB: writer, Migrations: migrations.All}).Status(ctx)
	if err != nil {
		return Check{label, Error, lang.Get(ctx, "The migration status could not be read.")}
	}
	pending := 0
	lastRegistered := ""
	for _, migration := range status {
		if migration.Registered {
			lastRegistered = migration.Name
			if migration.Batch == 0 {
				pending++
			}
		}
	}
	if len(status) > 0 && status[len(status)-1].Name > lastRegistered {
		return Check{label, Error, lang.Get(ctx, "The database contains migrations newer than those known to this build.")}
	}
	if pending > 0 {
		return Check{label, Error, fmt.Sprintf(lang.Get(ctx, "Migrations to apply: %d. Run laravel migrate:status for details."), pending)}
	}
	for _, table := range []string{"store_identity", "customer_field_policy", "shop_orders"} {
		present, err := writer.Schema().HasTable(ctx, table)
		if err != nil {
			return Check{label, Error, lang.Get(ctx, "The essential tables could not be checked.")}
		}
		if !present {
			return Check{label, Error, fmt.Sprintf(lang.Get(ctx, "Essential table missing: %s."), table)}
		}
	}
	return Check{label, OK, lang.Get(ctx, "Migrations applied and essential tables present.")}
}
