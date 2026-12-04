package main

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"app/internal/deploymentdb"
)

func (i firstInstall) openEmptyDatabase(ctx context.Context, apply bool) (*pgx.Conn, error) {
	address := i.spec.values["DB_WRITE_URL"]
	if address == "" {
		address = i.spec.values["DATABASE_URL"]
	}
	parsed, err := deploymentdb.Address(address, "shop-first-install")
	if err != nil {
		return nil, err
	}
	conn, err := pgx.Connect(ctx, parsed.String())
	if err != nil {
		return nil, errors.New("connessione al database di installazione non disponibile")
	}
	if err := inspectEmptyDatabase(ctx, conn, apply); err != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = conn.Close(closeCtx)
		return nil, err
	}
	return conn, nil
}

func inspectEmptyDatabase(ctx context.Context, conn *pgx.Conn, apply bool) error {
	if apply {
		if err := deploymentdb.Lock(ctx, conn); err != nil {
			return err
		}
	}
	if err := deploymentdb.CheckOffline(ctx, conn); err != nil {
		return err
	}
	if err := deploymentdb.CheckEmpty(ctx, conn); err != nil {
		return err
	}
	var writable bool
	err := conn.QueryRow(ctx, `SELECT
		coalesce(pg_catalog.current_schema() = 'public', false)
		AND pg_catalog.has_schema_privilege('public', 'CREATE')
		AND pg_catalog.current_setting('server_encoding') = 'UTF8'`).Scan(&writable)
	if err != nil || !writable {
		return errors.New("serve un database UTF-8 con schema predefinito public scrivibile dall’utente del negozio")
	}
	return nil
}
