package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/internal/deploymentdb"
	"app/internal/diskatomic"
	"app/internal/shops"
	"app/support/operations"
)

func upgradeShop(ctx context.Context, shop *laravel.App, env *config.Env, first bool, report *shops.DatabaseReport) error {
	fail := func(message string) error {
		report.Failure = message
		return errors.New(message)
	}
	var pending []string
	if !first {
		plan, err := operations.PlanUpgrade(shop.Context(ctx))
		if err != nil {
			return fail(err.Error())
		}
		report.Applied, report.Next = plan.Applied, plan.Next
		if plan.Next == "" {
			return nil
		}
		pending = plan.Pending
		if dir := env.String("SHOP_DATABASE_BACKUPS", ""); dir != "" {
			name, err := backupShopDatabase(ctx, env.String("DATABASE_URL", ""), dir)
			if err != nil {
				return fail("Backup non riuscito. Verifica spazio, permessi, pg_dump e pg_restore.")
			}
			report.Backup = name
		}
	}
	before := report.Applied
	runErr := shop.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force")
	plan, err := operations.PlanUpgrade(shop.Context(ctx))
	if err != nil {
		return fail(err.Error())
	}
	report.Applied, report.Next = plan.Applied, plan.Next
	if !first {
		report.Added = max(0, plan.Applied-before)
		report.Migrations = pending[:min(report.Added, len(pending))]
	}
	if runErr != nil || plan.Next != "" {
		return fail("Migrazione non completata. Verifica lo schema prima del riavvio.")
	}
	return nil
}

func backupShopDatabase(ctx context.Context, dsn, dir string) (string, error) {
	address, err := deploymentdb.Address(dsn, "shop-upgrade")
	if err != nil {
		return "", err
	}
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("directory backup non privata")
	}
	file, err := os.CreateTemp(dir, time.Now().UTC().Format("20060102T150405Z")+"-*.partial")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err = deploymentdb.PostgresCommand(ctx, address, nil, file, "pg_dump", "--format=custom", "--quote-all-identifiers", "--no-password"); err != nil {
		return "", err
	}
	if err = file.Sync(); err != nil {
		return "", err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if err = deploymentdb.PostgresCommand(ctx, nil, file, nil, "pg_restore", "--file="+os.DevNull); err != nil {
		return "", err
	}
	target := strings.TrimSuffix(file.Name(), ".partial") + ".dump"
	if err = diskatomic.RenameNew(file.Name(), target); err != nil {
		return "", err
	}
	return filepath.Base(target), diskatomic.SyncDir(dir)
}
