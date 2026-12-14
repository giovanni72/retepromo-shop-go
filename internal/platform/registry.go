// Package platform owns the SaaS registry. Store handlers never receive its credentials.
package platform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"app/internal/deploymentdb"
	"app/internal/sharedcatalog"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

type Registry struct {
	feeds   []string
	editor  *sharedcatalog.Catalog
	node    string
	ssr     bool
	modules string
	catalog *sharedcatalog.Catalog
	dsn     string
	conn    *db.DB
	address url.URL
	key     *crypt.Encrypter
	root    string
	local   bool

	dedicatedSync bool
}

type Store struct {
	Expired      bool   `json:"expired,omitempty"`
	Configurator bool   `json:"configurator"`
	ID           string `json:"id"`
	Domain       string `json:"domain"`
	State        string `json:"state"`
	Revision     int64  `json:"revision"`
	Challenge    string `json:"challenge,omitempty"`
	Database     string `json:"database"`
	sealed       string
}

type credentials struct {
	ID       string
	Password string
	AppKey   string
	ShopKey  string
}

var platformPath = regexp.MustCompile(`^/retepromo_platform(_[a-z0-9_]+)?$`)
var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var storeID = regexp.MustCompile(`^shop_[a-f0-9]{24}$`)

func domain(raw string) (string, error) {
	host := strings.ToLower(raw)
	if len(host) > 253 || !strings.Contains(host, ".") || net.ParseIP(host) != nil {
		return "", errors.New("dominio non valido")
	}
	for part := range strings.SplitSeq(host, ".") {
		if !label.MatchString(part) {
			return "", errors.New("dominio non valido")
		}
	}
	return host, nil
}

func Open(env *config.Env) (*Registry, error) {
	node := env.String("PLATFORM_NODE", "local")
	if !label.MatchString(node) {
		return nil, errors.New("PLATFORM_NODE non valido")
	}
	addr, err := deploymentdb.Address(env.String("PLATFORM_DATABASE_URL", ""), "retepromo-platform")
	if err != nil {
		return nil, errors.New("PLATFORM_DATABASE_URL non valido")
	}
	if !platformPath.MatchString(addr.Path) {
		return nil, errors.New("serve un database dedicato retepromo_platform")
	}
	key, err := crypt.New(env.String("PLATFORM_KEY", ""), crypt.AES256GCM)
	if err != nil {
		return nil, errors.New("PLATFORM_KEY non valida")
	}
	root := env.String("TENANT_STORAGE_ROOT", "")
	if !filepath.IsAbs(root) || filepath.Clean(root) == "/" {
		return nil, errors.New("TENANT_STORAGE_ROOT deve indicare una directory privata assoluta")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("la directory TENANT_STORAGE_ROOT deve essere privata (0700)")
	}
	conn, err := db.Open(db.Config{URL: addr.String(), MaxConnections: 6}, postgres.Driver)
	if err != nil {
		return nil, errors.New("configurazione PostgreSQL della piattaforma non valida")
	}
	dsn := addr.String()
	addr.User = nil
	return &Registry{
		node: node, ssr: env.Bool("INERTIA_SSR", false), modules: env.String("PLATFORM_MODULE_ROOT", ""),
		dsn: dsn, conn: conn, address: *addr, key: key, root: filepath.Clean(root),
		local:         env.String("APP_ENV", "production") == "local",
		dedicatedSync: env.Bool("TENANT_SYNC_DEDICATED", false),
	}, nil
}
func (r *Registry) Close() error { return r.conn.Close() }

func (r *Registry) Init(ctx context.Context) error {
	if _, err := r.conn.Pool().ExecContext(ctx, "REVOKE ALL ON DATABASE "+pgx.Identifier{r.address.Path[1:]}.Sanitize()+" FROM PUBLIC"); err != nil {
		return err
	}
	_, err := (db.Migrator{DB: r.conn, Migrations: []db.Migration{
		{Name: "2026_12_14_000001_create_platform_stores", Run: func(ctx context.Context) error {
			_, err := db.Exec(ctx, `CREATE TABLE platform_stores(
    id text PRIMARY KEY CHECK(id ~ '^shop_[a-f0-9]{24}$'),
    domain text UNIQUE NOT NULL CHECK(domain=lower(domain)),
    state text NOT NULL DEFAULT 'preparing' CHECK(state IN ('preparing','active','suspended','maintenance')),
    revision bigint NOT NULL DEFAULT 1,
    challenge text NOT NULL,
    database_name text UNIQUE NOT NULL CHECK(database_name ~ '^shop_[a-f0-9]{24}$'),
    sealed text NOT NULL,
    verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK(state <> 'active' OR verified_at IS NOT NULL)
   )`)
			return err
		}},
		{Name: "2026_12_14_000002_platform_backups", Run: func(ctx context.Context) error {
			_, err := db.Exec(ctx, `CREATE TABLE platform_backups(store_id text REFERENCES platform_stores(id),digest text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(store_id,digest))`)
			return err
		}}, {Name: "2026_12_14_000003_backup_revisions", Run: func(ctx context.Context) error {
			_, err := db.Exec(ctx, `CREATE TABLE platform_backup_revisions(store_id text NOT NULL,digest text NOT NULL,revision bigint NOT NULL CHECK(revision>0),PRIMARY KEY(store_id,digest,revision),FOREIGN KEY(store_id,digest) REFERENCES platform_backups(store_id,digest))`)
			return err
		}}, {Name: "2026_12_14_000004_platform_operations", Run: func(ctx context.Context) error {
			for _, stmt := range []string{
				`ALTER TABLE platform_stores ADD COLUMN configurator boolean NOT NULL DEFAULT false, ADD COLUMN plan_revision bigint NOT NULL DEFAULT 0, ADD COLUMN plan text NOT NULL DEFAULT '', ADD COLUMN paid_until date`,
				`CREATE TABLE platform_actions(request_id text PRIMARY KEY, actor text NOT NULL, operation text NOT NULL, domain text NOT NULL, started_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz, succeeded boolean)`,
				`CREATE INDEX platform_actions_recent ON platform_actions(started_at DESC)`,
			} {
				if _, err := db.Exec(ctx, stmt); err != nil {
					return err
				}
			}
			return nil
		}}, {Name: "2026_12_14_000005_platform_sales", Run: salesSchema}}}).Migrate(ctx)
	return err
}

const storeFields = "id, domain, state, revision, challenge, database_name, sealed, configurator, coalesce(access_until <= now(),false)"

func readStore(row interface{ Scan(...any) error }) (Store, error) {
	var s Store
	err := row.Scan(&s.ID, &s.Domain, &s.State, &s.Revision, &s.Challenge, &s.Database, &s.sealed, &s.Configurator, &s.Expired)
	return s, err
}

func (r *Registry) ByID(ctx context.Context, id string) (Store, error) {
	return readStore(r.conn.Pool().QueryRowContext(ctx, "SELECT "+storeFields+" FROM platform_stores WHERE id=$1 AND node=$2", id, r.node))
}
func (r *Registry) lookup(ctx context.Context, host string) (Store, error) {
	if strings.Contains(host, ":") {
		h, port, err := net.SplitHostPort(host)
		n, e := strconv.ParseUint(port, 10, 16)
		if err != nil || e != nil || n == 0 || strings.HasPrefix(host, "[") {
			return Store{}, sql.ErrNoRows
		}
		host = h
	}
	host, err := domain(host)
	if err != nil {
		return Store{}, sql.ErrNoRows
	}
	return readStore(r.conn.Pool().QueryRowContext(ctx, "SELECT "+storeFields+" FROM platform_stores WHERE domain=$1 AND node=$2", host, r.node))
}
func (r *Registry) reserve(ctx context.Context, host string) (Store, error) {
	host, err := domain(host)
	if err != nil {
		return Store{}, err
	}
	id := fmt.Sprintf("shop_%x", internalID())
	secret, err := r.key.Encrypt(credentials{ID: id, Password: rand.Text(), AppKey: crypt.GenerateKey(crypt.AES256GCM), ShopKey: crypt.GenerateKey(crypt.AES256GCM)})
	if err != nil {
		return Store{}, err
	}
	_, err = r.conn.Pool().ExecContext(ctx, `INSERT INTO platform_stores(id,domain,database_name,challenge,sealed,node)
 VALUES($1,$2,$1,$3,$4,$5) ON CONFLICT(domain) DO NOTHING`, id, host, rand.Text(), secret, r.node)
	if err != nil {
		return Store{}, err
	}
	return r.lookup(ctx, host)
}

func internalID() [12]byte {
	var id [12]byte
	rand.Read(id[:])
	return id
}

func (r *Registry) settings(s Store) (map[string]string, error) {
	c, err := r.key.Decrypt[credentials](s.sealed)
	if err != nil || c.ID != s.ID || !storeID.MatchString(s.ID) || !storeID.MatchString(s.Database) || c.Password == "" || c.AppKey == "" || c.ShopKey == "" {
		return nil, errors.New("credenziali negozio non valide")
	}
	if _, err := domain(s.Domain); err != nil {
		return nil, err
	}
	addr := r.address
	addr.User = url.UserPassword(s.ID, c.Password)
	addr.Path = "/" + s.Database
	addr.RawPath = ""
	env := "production"
	scheme := "https"
	if strings.HasSuffix(s.Domain, ".test") {
		if !r.local {
			return nil, errors.New("dominio di test fuori da ambiente locale")
		}
		env = "local"
		scheme = "http"
	}
	values := map[string]string{
		"INERTIA_SSR":           strconv.FormatBool(r.ssr),
		"SESSION_SECURE_COOKIE": strconv.FormatBool(scheme == "https"), "APP_ENV": env, "APP_DEBUG": "false", "APP_URL": scheme + "://" + s.Domain,
		"APP_KEY": c.AppKey, "SHOP_APP_KEY": c.ShopKey,
		"DATABASE_URL": addr.String(), "DB_MAX_CONNECTIONS": "4",
		"CATALOG_MEDIA_ROOT":    filepath.Join(r.root, s.ID, s.Database, "media"),
		"ERROR_JOURNAL_ENABLED": "false", "CACHE_STORE": "database", "SESSION_DRIVER": "database", "QUEUE_CONNECTION": "database",
		"MAIL_MAILER": "smtp", "MAIL_FROM_ADDRESS": "noreply@" + s.Domain, "PLATFORM_STORE_ID": s.ID, "BROADCAST_CONNECTION": "discard", "OTEL_SDK_DISABLED": "true",
	}
	if s.Configurator {
		values["SHOP_CONFIGURATOR"] = "module"
		values["SHOP_MODULE_ROOT"] = r.modules
	} else {
		values["SHOP_CONFIGURATOR"] = "disabled"
	}
	return values, nil
}

func (r *Registry) stores(ctx context.Context) ([]Store, error) {
	rows, err := r.conn.Pool().QueryContext(ctx, "SELECT "+storeFields+" FROM platform_stores WHERE node=$1 ORDER BY domain", r.node)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stores := []Store{}
	for rows.Next() {
		s, err := readStore(rows)
		if err != nil {
			return nil, err
		}
		stores = append(stores, s)
	}
	return stores, rows.Err()
}
