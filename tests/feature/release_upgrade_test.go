package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/database/migrations"
	"app/support/operations"
	"app/tests"
)

func TestDeploymentSchemaAcceptsOnlyAnAppliedPrefix(t *testing.T) {
	ctx := tests.New(t).Context()
	if err := operations.CheckUpgrade(ctx, true); err != nil {
		t.Fatal(err)
	}
	migrationsTable := db.Table("migrations")
	last := migrations.All[len(migrations.All)-1].Name
	if _, err := migrationsTable.WhereEq("migration", last).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if err := operations.CheckUpgrade(ctx, false); err != nil {
		t.Fatalf("the candidate should plan one forward migration: %v", err)
	}
	if err := operations.CheckUpgrade(ctx, true); err == nil {
		t.Fatal("the candidate was allowed to become ready with pending migrations")
	}
	if _, err := migrationsTable.WhereEq("migration", migrations.All[0].Name).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if err := operations.CheckUpgrade(ctx, false); err == nil {
		t.Fatal("the candidate planned a migration before an already applied migration")
	}
}
