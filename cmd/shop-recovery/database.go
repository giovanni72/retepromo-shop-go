package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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

func postgresCommand(ctx context.Context, address *url.URL, input io.Reader, output io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = os.Environ()
	if address != nil {
		passFile, cleanup, err := passwordFile(address)
		if err != nil {
			return err
		}
		defer cleanup()
		cmd.Env = append(cmd.Env, "PGHOST="+address.Hostname(), "PGPORT="+address.Port(),
			"PGDATABASE="+strings.TrimPrefix(address.Path, "/"), "PGUSER="+address.User.Username(), "PGPASSFILE="+passFile)
		envKeys := map[string]string{
			"application_name": "PGAPPNAME", "target_session_attrs": "PGTARGETSESSIONATTRS",
			"sslmode": "PGSSLMODE", "sslrootcert": "PGSSLROOTCERT", "sslcert": "PGSSLCERT", "sslkey": "PGSSLKEY", "connect_timeout": "PGCONNECT_TIMEOUT",
		}
		for key, value := range address.Query() {
			cmd.Env = append(cmd.Env, envKeys[key]+"="+value[0])
		}
	}
	cmd.Stdin, cmd.Stdout = input, output
	return cmd.Run()
}

func passwordFile(address *url.URL) (string, func(), error) {
	dir, err := os.MkdirTemp("", ".shop-postgres-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	path := filepath.Join(dir, "pass")
	password, _ := address.User.Password()
	escape := strings.NewReplacer(`\`, `\\`, `:`, `\:`)
	fields := []string{address.Hostname(), address.Port(), strings.TrimPrefix(address.Path, "/"), address.User.Username(), password}
	for i, field := range fields {
		fields[i] = escape.Replace(field)
	}
	if err := os.WriteFile(path, []byte(strings.Join(fields, ":")+"\n"), 0o600); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}
