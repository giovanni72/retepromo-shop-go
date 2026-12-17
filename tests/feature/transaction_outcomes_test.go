package feature_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"app/support/operationlog"
	"app/tests"
)

func TestTransactionDiagnosticsFollowOuterCommit(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Run("transaction scope", func(t *testing.T) {
		shop := tests.New(t)
		pool, err := db.Open(db.Config{URL: config.From(shop.Context()).Database.URL}, postgres.Driver)
		if err != nil {
			t.Fatal(err)
		}
		defer pool.Close()
		ctx := pool.Context(shop.Context())
		failure := errors.New("private reason")
		for id, expected := range []error{nil, failure} {
			err := db.Transaction(ctx, func(tx context.Context) error {
				if err := db.Transaction(tx, func(inner context.Context) error {
					operationlog.Observe(inner, "checkout.place", int64(id+1))
					return nil
				}); err != nil {
					return err
				}
				return expected
			})
			if err != expected {
				t.Fatal(err)
			}
		}
	})
	logs := output.String()
	if !strings.Contains(logs, "operation=checkout.place resource_id=1 outcome=committed") || !strings.Contains(logs, `operation=checkout.place resource_id=2 outcome="rolled back"`) || strings.Contains(logs, "private reason") {
		t.Fatal(logs)
	}
}
