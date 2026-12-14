// Package sharedcatalog owns immutable supplier snapshots. A published snapshot
// doubles as a durable event, so consumers can catch up without a message broker.
package sharedcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"

	"app/internal/deploymentdb"
)

type Catalog struct {
	conn   *db.DB
	name   string
	writer bool
}

var catalogPath = regexp.MustCompile(`^/retepromo_catalog(_[a-z0-9_]+)?$`)

func Open(ctx context.Context, dsn string, writer bool) (*Catalog, error) {
	addr, err := deploymentdb.Address(dsn, "retepromo-catalog")
	if err != nil || !catalogPath.MatchString(addr.Path) {
		return nil, errors.New("URL database catalogo non valido")
	}
	conn, err := db.Open(db.Config{URL: addr.String(), MaxConnections: 4}, postgres.Driver)
	if err != nil {
		return nil, errors.New("database catalogo non disponibile")
	}
	if !writer {
		var ok bool
		err = conn.Pool().QueryRowContext(ctx, `SELECT NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolbypassrls)
 AND has_table_privilege('catalog_events','SELECT') AND has_table_privilege('catalog_terms','SELECT')
 AND NOT has_any_column_privilege('catalog_import_requests','SELECT')
 AND NOT has_any_column_privilege('catalog_import_preview','SELECT')
 AND NOT EXISTS (
 SELECT 1 FROM pg_tables WHERE schemaname='public' AND (has_table_privilege(quote_ident(schemaname)||'.'||quote_ident(tablename),'DELETE,TRUNCATE')
 OR has_any_column_privilege(quote_ident(schemaname)||'.'||quote_ident(tablename),'INSERT,UPDATE')))
 FROM pg_roles WHERE rolname=current_user`).Scan(&ok)
		if err != nil || !ok {
			conn.Close()
			return nil, errors.New("verificare le migrazioni e il ruolo catalogo di sola lettura senza accesso a richieste e anteprime")
		}
	}
	return &Catalog{conn, addr.Path[1:], writer}, nil
}

func (c *Catalog) Close() error { return c.conn.Close() }

func (c *Catalog) Init(ctx context.Context) error {
	if !c.writer {
		return errors.New("catalogo in sola lettura")
	}
	if _, err := c.conn.Pool().ExecContext(ctx, "REVOKE ALL ON DATABASE "+pgx.Identifier{c.name}.Sanitize()+" FROM PUBLIC"); err != nil {
		return err
	}
	_, err := (db.Migrator{DB: c.conn, Migrations: []db.Migration{{Name: "2026_12_14_000001_supplier_revisions", Run: func(ctx context.Context) error {
		for _, statement := range []string{
			`CREATE TABLE catalog_events(revision bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, source text NOT NULL,supplier text NOT NULL,request_id text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),published_at timestamptz,UNIQUE(source,supplier,request_id))`,
			`CREATE INDEX catalog_events_current ON catalog_events(source,supplier,revision DESC) WHERE published_at IS NOT NULL`,
			`CREATE TABLE catalog_files(digest text PRIMARY KEY,content_type text NOT NULL,content bytea NOT NULL)`,
			`CREATE TABLE catalog_objects(digest text PRIMARY KEY,body jsonb NOT NULL)`,
			`CREATE TABLE catalog_attachments(object_digest text REFERENCES catalog_objects(digest),file_digest text REFERENCES catalog_files(digest),PRIMARY KEY(object_digest,file_digest))`,
			`CREATE TABLE catalog_entries(revision bigint REFERENCES catalog_events(revision),original_id bigint CHECK(original_id>0),object_digest text NOT NULL REFERENCES catalog_objects(digest),PRIMARY KEY(revision,original_id))`,
			`CREATE TABLE catalog_retirements(revision bigint REFERENCES catalog_events(revision),original_id bigint NOT NULL,PRIMARY KEY(revision,original_id))`,
		} {
			if _, err := db.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}}, {Name: "2026_12_14_000002_supplier_search", Run: func(ctx context.Context) error {
		for _, statement := range []string{
			`CREATE EXTENSION IF NOT EXISTS pg_trgm`,
			`CREATE INDEX catalog_shared_search ON catalog_objects USING gin (lower(coalesce(body#>>'{Product,model}','')||' '||coalesce(body#>>'{Product,italian,name}','')||' '||coalesce(body#>>'{Product,english,name}','')) gin_trgm_ops)`,
			`CREATE INDEX catalog_shared_filters ON catalog_objects ((body->'Brand'->>'id'),(body->>'Category'))`,
			`CREATE INDEX catalog_shared_content ON catalog_entries (object_digest,revision)`,
		} {
			if _, err := db.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}}, {Name: "2026_12_14_000003_import_requests", Run: func(ctx context.Context) error {
		if _, err := db.Exec(ctx, `CREATE TABLE catalog_import_requests(id text PRIMARY KEY,supplier text NOT NULL,actor text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),finished_at timestamptz,succeeded boolean)`); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "CREATE UNIQUE INDEX catalog_one_pending ON catalog_import_requests(supplier) WHERE finished_at IS NULL")
		return err
	}}, {Name: "2026_12_14_000004_koala_selection", Run: func(ctx context.Context) error {
		for _, statement := range []string{
			`ALTER TABLE catalog_import_requests ADD COLUMN options jsonb NOT NULL DEFAULT '{"Mode":"full"}', ADD COLUMN processed integer NOT NULL DEFAULT 0`,
			`CREATE TABLE catalog_terms(supplier text NOT NULL,kind text NOT NULL,source_id bigint NOT NULL,brand bigint NOT NULL,name text NOT NULL,body jsonb NOT NULL,PRIMARY KEY(supplier,kind,source_id))`,
			`CREATE TABLE catalog_import_preview(supplier text NOT NULL, scan text NOT NULL, brand bigint NOT NULL, brand_name text NOT NULL, original_id bigint NOT NULL, model text NOT NULL, name text NOT NULL, sku text NOT NULL, cost text NOT NULL, currency text NOT NULL, variants integer NOT NULL, photos jsonb NOT NULL, previews jsonb NOT NULL DEFAULT '{}', PRIMARY KEY(supplier,original_id))`,
			`CREATE INDEX catalog_preview_brand ON catalog_import_preview(supplier,brand,original_id)`,
			`ALTER TABLE catalog_entries ADD COLUMN stock_at timestamptz`,
		} {
			if _, err := db.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}}, {Name: "2026_12_15_000005_variant_keys", Run: variantIdentities}, {Name: "2026_12_15_000006_variant_index", Run: variantIndex}}}).Migrate(ctx)
	return err
}

type Event struct {
	Revision         int64
	Source, Supplier string
}

func (c *Catalog) Events(ctx context.Context, after int64) ([]Event, error) {
	rows, err := c.conn.Pool().QueryContext(ctx, "SELECT revision,source,supplier FROM catalog_events WHERE published_at IS NOT NULL AND revision>$1 ORDER BY revision LIMIT 100", after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.Revision, &e.Source, &e.Supplier); err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}
func (c *Catalog) Check(ctx context.Context, refs []int64) error {
	if len(refs) == 0 {
		return nil
	}
	if c == nil {
		return errors.New("catalogo necessario per il ripristino")
	}
	var n int
	err := c.conn.Pool().QueryRowContext(ctx, "SELECT count(*) FROM catalog_events WHERE published_at IS NOT NULL AND revision=ANY($1::bigint[])", refs).Scan(&n)
	if err != nil || n != len(refs) {
		return errors.New("revisioni comuni mancanti o non disponibili")
	}
	return nil
}
func (c *Catalog) Batch(ctx context.Context, revision int64, ids []int64) (map[int64]Item, error) {
	items, err := c.AdminBatch(ctx, revision, ids)
	for id, item := range items {
		if item.Status == "draft" {
			delete(items, id)
		}
	}
	return items, err
}
func (c *Catalog) AdminBatch(ctx context.Context, revision int64, ids []int64) (map[int64]Item, error) {
	if len(ids) > 500 {
		return nil, errors.New("massimo 500 articoli per lettura")
	}
	rows, err := c.conn.Pool().QueryContext(ctx, `SELECT original_id,body,coalesce(stock_at,published_at) FROM catalog_entries JOIN catalog_events USING(revision)
 JOIN catalog_objects ON digest=object_digest WHERE published_at IS NOT NULL AND revision=$1 AND original_id=ANY($2::bigint[])`, revision, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[int64]Item{}
	for rows.Next() {
		var id int64
		var raw []byte
		var item Item
		if err := rows.Scan(&id, &raw, &item.PublishedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		result[id] = item
	}
	return result, rows.Err()
}
