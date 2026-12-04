package operations

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/db"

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
		return []Check{{"Database", Error, "Connessione al database non disponibile."}}
	}
	return []Check{{"Database", OK, "Connessione riuscita."}, schema(ctx, writer)}
}

func schema(ctx context.Context, writer *db.DB) Check {
	const label = "Schema database"
	status, err := (db.Migrator{DB: writer, Migrations: migrations.All}).Status(ctx)
	if err != nil {
		return Check{label, Error, "Impossibile leggere lo stato delle migrazioni."}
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
		return Check{label, Error, "Il database contiene migrazioni successive a quelle note a questa build."}
	}
	if pending > 0 {
		return Check{label, Error, fmt.Sprintf("Migrazioni da applicare: %d. Esegui laravel migrate:status per i dettagli.", pending)}
	}
	for _, table := range []string{"store_identity", "customer_field_policy", "shop_orders"} {
		present, err := writer.Schema().HasTable(ctx, table)
		if err != nil {
			return Check{label, Error, "Impossibile verificare le tabelle essenziali."}
		}
		if !present {
			return Check{label, Error, "Tabella essenziale mancante: " + table + "."}
		}
	}
	return Check{label, OK, "Migrazioni applicate e tabelle essenziali presenti."}
}
