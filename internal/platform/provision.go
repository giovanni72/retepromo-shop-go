package platform

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"app/database/migrations"
	"app/internal/deploymentdb"
	"app/support/operations"
)

// PostgreSQL forbids CREATE DATABASE in a transaction. Hold a session lock
// across provisioning so a retry can safely resume at the last durable step.
func (r *Registry) provision(ctx context.Context, s Store, admin string) error {
	settings, err := r.settings(s)
	if err != nil {
		return err
	}
	target, _ := url.Parse(settings["DATABASE_URL"])
	provisioner, err := deploymentdb.Address(admin, "retepromo-provision")
	if err != nil || provisioner.Host != r.address.Host || provisioner.Path != r.address.Path {
		return errors.New("PLATFORM_PROVISION_URL deve puntare allo stesso registro")
	}
	conn, err := pgx.Connect(ctx, provisioner.String())
	if err != nil {
		return errors.New("accesso al provisioning PostgreSQL non disponibile")
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 41))", s.ID); err != nil {
		return err
	}
	role := pgx.Identifier{s.ID}.Sanitize()
	database := pgx.Identifier{s.Database}.Sanitize()
	var safe bool
	err = conn.QueryRow(ctx, `SELECT rolcanlogin AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls) FROM pg_roles WHERE rolname=$1`, s.ID).Scan(&safe)
	if errors.Is(err, pgx.ErrNoRows) {
		password, _ := target.User.Password()
		if _, err := conn.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '"+strings.ReplaceAll(password, "'", "''")+"'"); err != nil {
			return errors.New("creazione ruolo negozio fallita")
		}
	} else if err != nil || !safe {
		return errors.New("ruolo negozio non valido")
	}
	var owner string
	err = conn.QueryRow(ctx, "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname=$1", s.Database).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+database+" OWNER "+role+" TEMPLATE template0 ALLOW_CONNECTIONS false"); err != nil {
			return fmt.Errorf("creazione database: %w", err)
		}
	} else if err != nil || owner != s.ID {
		return errors.New("proprietario database non valido")
	}
	if _, err := conn.Exec(ctx, "REVOKE ALL ON DATABASE "+database+" FROM PUBLIC"); err != nil {
		return err
	}
	_, err = conn.Exec(ctx, "ALTER DATABASE "+database+" ALLOW_CONNECTIONS true")
	return err
}

func (r *Registry) Create(ctx context.Context, host, admin string) (Store, error) {
	s, err := r.reserve(ctx, host)
	if err != nil || s.State != "preparing" {
		return s, err
	}
	lock, err := r.lease(ctx, s, true)
	if err != nil {
		return s, err
	}
	defer lock.Close(context.Background())
	if err = r.provision(ctx, s, admin); err != nil {
		return s, err
	}
	return s, r.schema(ctx, s, true)
}

func (r *Registry) schema(ctx context.Context, s Store, migrate bool) error {
	settings, err := r.settings(s)
	if err != nil {
		return err
	}
	if migrate {
		private, err := os.OpenRoot(r.root)
		if err != nil {
			return err
		}
		defer private.Close()
		if err := private.MkdirAll(s.ID+"/"+s.Database+"/media", 0700); err != nil {
			return err
		}
	}
	root, err := os.OpenRoot(settings["CATALOG_MEDIA_ROOT"])
	if err != nil {
		return err
	}
	root.Close()
	conn, err := db.Open(db.Config{URL: settings["DATABASE_URL"], MaxConnections: 2}, postgres.Driver)
	if err != nil {
		return errors.New("connessione del negozio non configurata")
	}
	defer conn.Close()
	if migrate {
		if _, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil {
			return err
		}
	}
	if migrate {
		if _, err := conn.Pool().ExecContext(ctx, `CREATE TABLE IF NOT EXISTS shop_catalog_events(revision bigint PRIMARY KEY CHECK(revision>0),source text NOT NULL,supplier text NOT NULL,received_at timestamptz NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		if _, err := conn.Pool().ExecContext(ctx, `CREATE TABLE IF NOT EXISTS shop_catalog_revisions(revision bigint PRIMARY KEY CHECK(revision>0))`); err != nil {
			return err
		}
	}
	if migrate {
		if err := ensureOffers(ctx, conn.Pool()); err != nil {
			return err
		}
	}
	return operations.CheckUpgrade(conn.Context(ctx), true)
}

func (r *Registry) verifyDomain(ctx context.Context, s Store) error {
	if r.local && strings.HasSuffix(s.Domain, ".test") {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	records, err := net.DefaultResolver.LookupTXT(ctx, "_retepromo."+s.Domain+".")
	if err != nil || !slices.Contains(records, s.Challenge) {
		return errors.New("record TXT _retepromo non verificato")
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", s.Domain+".")
	if err != nil || len(ips) == 0 {
		return errors.New("indirizzo dominio non disponibile")
	}
	for _, ip := range ips {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() {
			return errors.New("indirizzo dominio non pubblico")
		}
		dialer := tls.Dialer{Config: &tls.Config{ServerName: s.Domain, MinVersion: tls.VersionTLS12}}
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), "443"))
		if err != nil {
			return errors.New("certificato TLS non verificato")
		}
		conn.Close()
	}
	return nil
}

func (r *Registry) change(ctx context.Context, s Store, state string) (Store, error) {
	switch state {
	case "active":
		if s.State == "active" {
			return s, nil
		}
		lock, err := r.lease(ctx, s, true)
		if err != nil {
			return s, err
		}
		defer lock.Close(context.Background())
		if err := r.schema(ctx, s, false); err != nil {
			return Store{}, err
		}
		if err := r.verifyDomain(ctx, s); err != nil {
			return Store{}, err
		}
	case "suspended", "maintenance":
		if s.State == "preparing" {
			return Store{}, errors.New("provisioning incompleto")
		}
	default:
		return Store{}, errors.New("stato non valido")
	}
	current, err := readStore(r.conn.Pool().QueryRowContext(ctx, `UPDATE platform_stores SET state=$1, revision=revision+1,
 verified_at=CASE WHEN $1='active' THEN now() ELSE verified_at END WHERE id=$2 AND revision=$3 RETURNING `+storeFields, state, s.ID, s.Revision))
	if errors.Is(err, sql.ErrNoRows) {
		return Store{}, errors.New("negozio modificato, rileggere lo stato")
	}
	return current, err
}
