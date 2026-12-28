package main

import (
	"context"
	"errors"
	"io"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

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
			report.ManualOnly = !errors.Is(err, operations.ErrMigrationStatus)
			return fail(err.Error())
		}
		report.Applied, report.Next = plan.Applied, plan.Next
		if plan.Next == "" {
			return nil
		}
		pending = plan.Pending
		if dir := env.String("SHOP_DATABASE_BACKUPS"); dir != "" {
			name, err := shops.MigrationBackup(ctx, env.String("MANAGED_SHOP"), env.String("DATABASE_URL"), dir)
			if err != nil {
				return fail("Backup non riuscito. Verifica spazio, permessi, pg_dump e pg_restore.")
			}
			report.Backup = name
		}
	}
	report.ManualOnly = true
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
