package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"app/internal/deploymentdb"
)

func clearPostgresEnv() {
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if strings.HasPrefix(key, "PG") {
			_ = os.Unsetenv(key)
		}
	}
}

func openOffline(ctx context.Context, address *url.URL) (*pgx.Conn, error) {
	conn, err := pgx.Connect(ctx, address.String())
	if err != nil {
		return nil, errors.New("Connessione al PostgreSQL non disponibile. Controlla host, utenza e TLS.")
	}
	if err := deploymentdb.Lock(ctx, conn); err != nil {
		closeConnection(conn)
		return nil, err
	}
	if err := deploymentdb.CheckOffline(ctx, conn); err != nil {
		closeConnection(conn)
		return nil, err
	}
	return conn, nil
}

func closeConnection(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = conn.Close(ctx)
}

func serverMajor(ctx context.Context, conn *pgx.Conn) (int, error) {
	var major int
	err := conn.QueryRow(ctx, "SELECT pg_catalog.current_setting('server_version_num')::integer / 10000").Scan(&major)
	if err != nil {
		return 0, errors.New("Impossibile leggere la versione di PostgreSQL.")
	}
	return major, nil
}

func migrationLedger(ctx context.Context, conn *pgx.Conn) (int, string, error) {
	var count int
	var ledger string
	err := conn.QueryRow(ctx, `SELECT count(*), coalesce(jsonb_agg(jsonb_build_array(id, migration, batch) ORDER BY id)::text, '[]')
		FROM public.migrations`).Scan(&count, &ledger)
	if err != nil || count == 0 {
		return 0, "", errors.New("Registro delle migrazioni RetePromo mancante o illeggibile.")
	}
	sum := sha256.Sum256([]byte(ledger))
	return count, hex.EncodeToString(sum[:]), nil
}

func originalKeys(ctx context.Context, conn *pgx.Conn) ([]string, error) {
	rows, err := conn.Query(ctx, "SELECT storage_key FROM public.media_files WHERE NOT purging")
	if err == nil {
		var keys []string
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		if err == nil {
			return keys, nil
		}
	}
	return nil, errors.New("Impossibile leggere i riferimenti alle immagini nel database.")
}
