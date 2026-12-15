package operations

import (
	"context"
	"errors"

	"go.laravel.com/db"

	"app/database/migrations"
)

func CheckUpgrade(ctx context.Context, ready bool) error {
	plan, err := PlanUpgrade(ctx)
	if err != nil {
		return err
	}
	if ready && plan.Next != "" {
		return errors.New("il registro non corrisponde allo schema richiesto per questa fase")
	}
	return nil
}

type UpgradePlan struct {
	Pending []string
	Applied int
	Next    string
}

var ErrMigrationStatus = errors.New("impossibile verificare il registro delle migrazioni")

func PlanUpgrade(ctx context.Context) (UpgradePlan, error) {
	var plan UpgradePlan
	status, err := (db.Migrator{DB: db.From(ctx), Migrations: migrations.All}).Status(ctx)
	if err != nil {
		return plan, ErrMigrationStatus
	}

	for _, migration := range status {
		if !migration.Registered || migration.Batch < 0 || (migration.Batch > 0 && plan.Next != "") {
			return plan, errors.New("Registro incompatibile. Sono presenti migrazioni sconosciute o fuori ordine.")
		}
		if migration.Batch == 0 {
			plan.Pending = append(plan.Pending, migration.Name)
			if plan.Next == "" {
				plan.Next = migration.Name
			}
		} else {
			plan.Applied++
		}
	}
	if plan.Applied == 0 {
		return plan, errors.New("il registro delle migrazioni è vuoto")
	}
	return plan, nil
}
