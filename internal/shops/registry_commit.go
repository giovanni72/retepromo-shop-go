package shops

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Only local registry work belongs here. A commit error must never cause a
// second execution of the callback or of a provisioning operation.
func (n *Network) planTransaction(ctx context.Context, action string, work func(pgx.Tx) error) error {
	tx, err := n.registry.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := work(tx); err != nil {
		return err
	}
	return commitPlan(ctx, n.registry, tx, action)
}

func commitPlan(ctx context.Context, pool *pgxpool.Pool, tx pgx.Tx, action string) error {
	var xid, started string
	err := tx.QueryRow(ctx, `SELECT pg_current_xact_id()::text, extract(epoch from pg_postmaster_start_time())::text`).Scan(&xid, &started)
	if err != nil {
		return err
	}
	err = tx.Commit(ctx)
	if err == nil {
		return nil
	}
	verify, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	var status string
	checkErr := pool.QueryRow(verify, `SELECT pg_xact_status($1::text::xid8)
 WHERE NOT pg_is_in_recovery() AND extract(epoch from pg_postmaster_start_time())::text=$2`, xid, started).Scan(&status)
	if checkErr == nil && status == "committed" {
		slog.WarnContext(ctx, "SaaS registry commit recovered", "operation", action)
		return nil
	}
	if checkErr != nil {
		status = "unknown"
	}
	slog.ErrorContext(ctx, "SaaS registry commit unconfirmed", "operation", action, "outcome", status)
	return err
}
