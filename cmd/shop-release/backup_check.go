package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"app/internal/deploymentdb"
)

func checkBackupDirectory(root string) error {
	dir := filepath.Join(root, "backups")
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		return errors.New("serve una directory backups privata e scrivibile (0700)")
	}
	// Even a remote backup needs a local activation log before migration.
	file, err := os.CreateTemp(dir, ".check-")
	if err != nil {
		return errors.New("impossibile creare il registro locale del backup")
	}
	_, writeErr := file.WriteString("check\n")
	if err := errors.Join(writeErr, file.Sync(), file.Close(), os.Remove(file.Name())); err != nil {
		return errors.New("verifica della scrittura del registro locale del backup fallita")
	}
	return nil
}

func (spec deploymentEnv) checkBackup(ctx context.Context, root string) error {
	if root != "" {
		if err := checkBackupDirectory(root); err != nil {
			return err
		}
		if _, err := spec.repository(root); err != nil {
			return err
		}
	}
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
