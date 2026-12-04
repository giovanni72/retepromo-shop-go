package operations

import (
	"context"
	"errors"

	"go.laravel.com/db"

	"app/database/migrations"
)

func CheckUpgrade(ctx context.Context, ready bool) error {
	status, err := (db.Migrator{DB: db.From(ctx), Migrations: migrations.All}).Status(ctx)
	if err != nil {
		return errors.New("impossibile verificare il registro delle migrazioni")
	}
	applied, pending := 0, 0
	for _, migration := range status {
		if !migration.Registered || (migration.Batch > 0 && pending > 0) {
			return errors.New("le migrazioni già applicate non sono un prefisso di quelle della release")
		}
		if migration.Batch == 0 {
			pending++
		} else {
			applied++
		}
	}
	if applied == 0 || (ready && pending > 0) {
		return errors.New("il registro non corrisponde allo schema richiesto per questa fase")
	}
	return nil
}
