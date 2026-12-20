package deploymentdb

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func Lock(ctx context.Context, conn *pgx.Conn) error {
	var locked bool
	err := conn.QueryRow(ctx, "SELECT pg_catalog.pg_try_advisory_lock(731954766823789)").Scan(&locked)
	if err != nil || !locked {
		return errors.New("impossibile acquisire il lock di installazione, backup e ripristino")
	}
	return nil
}

func Address(database, application string) (*url.URL, error) {
	invalid := errors.New("Serve un URL PostgreSQL esplicito con un singolo host, utente e nome del database.")
	parsed, err := url.Parse(database)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") || parsed.Hostname() == "" ||
		strings.ContainsAny(parsed.Hostname(), ",/ ") || parsed.User.Username() == "" || parsed.Fragment != "" {
		return nil, invalid
	}
	name := strings.TrimPrefix(parsed.Path, "/")
	if name == "" || strings.ContainsAny(name, "/=\x00") {
		return nil, invalid
	}
	port := parsed.Port()
	if port == "" {
		port = "5432"
	}
	if value, err := strconv.ParseUint(port, 10, 16); err != nil || value == 0 {
		return nil, invalid
	}
	parsed.Host = net.JoinHostPort(parsed.Hostname(), port)
	password, _ := parsed.User.Password()
	if strings.ContainsAny(parsed.User.Username()+password+name, "\r\n\x00") {
		return nil, invalid
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return nil, invalid
	}
	for key, values := range query {
		if len(values) != 1 || strings.ContainsRune(values[0], 0) {
			return nil, errors.New("Gli argomenti dell’URL PostgreSQL devono avere un solo valore valido.")
		}
		switch key {
		case "sslmode", "sslrootcert", "sslcert", "sslkey", "connect_timeout", "application_name", "target_session_attrs":
		default:
			return nil, errors.New("L’URL PostgreSQL contiene un argomento non supportato per le operazioni di installazione e recupero.")
		}
	}
	if query.Get("sslmode") == "" {
		query.Set("sslmode", "prefer")
	}
	query.Set("target_session_attrs", "read-write")
	query.Set("connect_timeout", "5")
	query.Set("application_name", application)
	parsed.RawQuery = query.Encode()
	return parsed, nil
}

func CheckOffline(ctx context.Context, conn *pgx.Conn) error {
	var active bool
	err := conn.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_stat_activity
		WHERE datname = pg_catalog.current_database() AND pid <> pg_catalog.pg_backend_pid() AND backend_type = 'client backend'
	)`).Scan(&active)
	if err != nil {
		return errors.New("Impossibile verificare le connessioni PostgreSQL.")
	}
	if active {
		return errors.New("Il database ha altre connessioni. Ferma applicazione, worker e accessi esterni prima di procedere.")
	}
	return nil
}

func CheckEmpty(ctx context.Context, conn *pgx.Conn) error {
	var occupied bool
	err := conn.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_namespace
		WHERE nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast', 'public')
		AND nspname !~ '^pg_(temp|toast_temp)_[0-9]+$'
		UNION ALL SELECT 1 FROM pg_catalog.pg_depend WHERE refclassid = 'pg_catalog.pg_namespace'::regclass
		AND refobjid = pg_catalog.to_regnamespace('public')
		UNION ALL SELECT 1 FROM pg_catalog.pg_extension WHERE extname <> 'plpgsql'
	)`).Scan(&occupied)
	if err != nil {
		return errors.New("Impossibile verificare che il database di destinazione sia vuoto.")
	}
	if occupied {
		return errors.New("Serve un database nuovo e vuoto, creato da template0.")
	}
	return nil
}

// CheckBackupAccess checks the dump role while the application is still online.
func CheckBackupAccess(ctx context.Context, address *url.URL) error {
	conn, err := pgx.Connect(ctx, address.String())
	if err != nil {
		return errors.New("connessione al database del backup non riuscita")
	}
	defer conn.Close(ctx)
	var missing string
	err = conn.QueryRow(ctx, `SELECT coalesce(string_agg(format('%I.%I',n.nspname,c.relname),', ' ORDER BY n.nspname,c.relname),'')
 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
 AND c.relkind IN ('r','p','S') AND
 (NOT has_schema_privilege(n.oid,'USAGE') OR NOT has_table_privilege(c.oid,'SELECT'))`).Scan(&missing)
	if err != nil {
		return errors.New("verifica dei permessi di backup non riuscita")
	}
	if missing != "" {
		return errors.New("backup impossibile, manca l’accesso in lettura a " + missing)
	}
	return nil
}
