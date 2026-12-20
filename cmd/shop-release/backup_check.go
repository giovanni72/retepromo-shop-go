package main

import (
	"context"
	"errors"
	"io"
	"time"

	"app/internal/deploymentdb"
)

func (spec deploymentEnv) checkBackup(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	database := spec.values["DB_WRITE_URL"]
	if database == "" {
		database = spec.values["DATABASE_URL"]
	}
	address, err := deploymentdb.Address(database, "shop-release-check")
	if err != nil {
		return err
	}
	if err = deploymentdb.CheckBackupAccess(ctx, address); err != nil {
		return err
	}
	if deploymentdb.PostgresCommand(ctx, address, nil, io.Discard, "pg_dump", "--no-password", "--schema-only", "--lock-wait-timeout=5s") != nil {
		return errors.New("verifica preventiva dello schema con pg_dump fallita")
	}
	if deploymentdb.PostgresCommand(ctx, nil, nil, io.Discard, "pg_restore", "--version") != nil {
		return errors.New("pg_restore non disponibile")
	}
	return nil
}
