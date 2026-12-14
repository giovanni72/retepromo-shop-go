package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.laravel.com/config"

	"app/internal/sharedcatalog"
	"app/internal/shopmodules"
	"app/support/koalasource"
)

func catalogCommand(ctx context.Context, env *config.Env, args []string) error {
	c, err := sharedcatalog.Open(ctx, env.String("CATALOG_WRITER_URL", ""), true)
	if err != nil {
		return err
	}
	defer c.Close()
	if args[0] == "catalog:init" && len(args) == 1 {
		return c.Init(ctx)
	}
	if args[0] == "catalog:process-imports" && len(args) == 1 {
		root := env.String("CATALOG_IMPORT_ROOT", "")
		if !filepath.IsAbs(root) || !privateDir(root) {
			return errors.New("cartella import privata mancante")
		}
		return c.ProcessImport(ctx, func(supplier, id string, opts sharedcatalog.ImportOptions) (int, error) {
			if !slices.Contains(strings.Fields(env.String("CATALOG_IMPORT_SUPPLIERS", "")), supplier) {
				return 0, errors.New("fornitore non abilitato")
			}
			return runKoala(ctx, env, c, &opts, []string{"catalog:import-koala", filepath.Join(root, supplier+".json"), id, supplier})
		})
	}
	if args[0] != "catalog:import-koala" || (len(args) != 3 && len(args) != 4) {
		return errors.New("uso: catalog:import-koala FILE ID_OPERAZIONE")
	}
	_, err = runKoala(ctx, env, c, nil, args)
	return err
}
func runKoala(ctx context.Context, env *config.Env, c *sharedcatalog.Catalog, opts *sharedcatalog.ImportOptions, args []string) (int, error) {
	info, err := os.Lstat(args[1])
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 1<<20 {
		return 0, errors.New("serve un file JSON privato (0600)")
	}
	data, err := os.ReadFile(args[1])
	var feed sharedcatalog.Feed
	if err != nil || json.Unmarshal(data, &feed) != nil || feed.Database.TLSMode != "verify_identity" || (feed.Files.TLSMode != "required" && feed.Files.TLSMode != "implicit") {
		return 0, errors.New("configurazione Koala non valida, verificare TLS")
	}
	if len(args) == 4 && args[3] != feed.Supplier {
		return 0, errors.New("fornitore diverso dal profilo")
	}
	d, f := feed.Database, feed.Files
	source := koalasource.Settings{Host: d.Host, Port: d.Port, Database: d.Database, Username: d.Username, TLSMode: d.TLSMode, LanguageID: d.LanguageID, Currency: feed.Currency}
	files := koalasource.FTPSettings{Host: f.Host, Port: f.Port, Username: f.Username, TLSMode: f.TLSMode, RootDirectory: f.RootDirectory, TimeoutSeconds: f.TimeoutSeconds, Passive: f.Passive}
	if source.Check() != "" || files.Check() != "" {
		return 0, errors.New("parametri database o file Koala non validi")
	}
	root := env.String(shopmodules.RootEnv, "")
	if root == "" {
		return 0, errors.New("modulo Koala non configurato")
	}
	entries, err := shopmodules.Load(root)
	if err != nil {
		return 0, err
	}
	for _, entry := range entries {
		if entry.ID != shopmodules.Koala || !entry.Enabled {
			continue
		}
		if _, err := shopmodules.VerifyEntry(root, entry); err != nil {
			return 0, err
		}
		connector, err := shopmodules.NewKoalaClient(root, entry)
		if err != nil {
			return 0, err
		}
		if err = connector.Ready(ctx); err != nil {
			return 0, err
		}
		ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
		defer cancel()
		if opts != nil {
			return c.RunImport(ctx, connector, feed, args[2], *opts)
		}
		rev, err := c.Import(ctx, connector, feed, args[2])
		if err != nil {
			return 0, err
		}
		fmt.Println(rev)
		return 0, nil
	}
	return 0, errors.New("modulo Koala non disponibile")
}

func (r *Registry) reconcile(ctx context.Context, s Store) error { return r.syncEvents(ctx, s, true) }
func (r *Registry) syncEvents(ctx context.Context, s Store, full bool) error {
	if s.State != "active" || r.catalog == nil {
		return errors.New("negozio non attivo o catalogo non configurato")
	}
	lock, err := r.lease(ctx, s, false)
	if err != nil {
		return err
	}
	defer releaseLease(lock)
	values, err := r.settings(s)
	if err != nil {
		return err
	}
	conn, err := pgx.Connect(ctx, values["DATABASE_URL"])
	if err != nil {
		return errors.New("negozio non raggiungibile")
	}
	defer conn.Close(context.Background())
	var after int64
	if !full {
		if err = conn.QueryRow(ctx, "SELECT COALESCE(max(revision),0) FROM shop_catalog_events").Scan(&after); err != nil {
			return err
		}
	}
	for {
		events, err := r.catalog.Events(ctx, after)
		if err != nil {
			return err
		}
		for _, event := range events {
			if _, err = conn.Exec(ctx, `INSERT INTO shop_catalog_events(revision,source,supplier) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, event.Revision, event.Source, event.Supplier); err != nil {
				return err
			}
			after = event.Revision
		}
		if len(events) < 100 {
			return nil
		}
	}
}

func ensureOffers(ctx context.Context, conn *sql.DB) error {
	for _, stmt := range []string{
		`CREATE TABLE IF NOT EXISTS shop_suppliers(supplier text PRIMARY KEY,automatic boolean NOT NULL DEFAULT false,version bigint NOT NULL DEFAULT 0,revision bigint NOT NULL DEFAULT 0, synced bigint NOT NULL DEFAULT 0, cursor_id bigint NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS shop_offers(supplier text REFERENCES shop_suppliers(supplier),original_id bigint NOT NULL,product_id bigint UNIQUE REFERENCES catalog_products(id) ON DELETE CASCADE,revision bigint REFERENCES shop_catalog_revisions(revision),enabled boolean NOT NULL,retired boolean NOT NULL DEFAULT false,excluded jsonb NOT NULL DEFAULT '[]',inherited_name text NOT NULL DEFAULT '',inherited_category bigint REFERENCES catalog_categories(id) ON DELETE SET NULL,inherited_brand bigint REFERENCES catalog_brands(id) ON DELETE SET NULL,PRIMARY KEY(supplier,original_id))`,
		`ALTER TABLE shop_offers ADD COLUMN IF NOT EXISTS hidden_images jsonb NOT NULL DEFAULT '[]'`,
		`CREATE TABLE IF NOT EXISTS shop_offer_variants(product_id bigint REFERENCES shop_offers(product_id) ON DELETE CASCADE ON UPDATE CASCADE,original_id bigint NOT NULL,variant_id bigint UNIQUE REFERENCES catalog_variants(id) ON DELETE CASCADE,PRIMARY KEY(product_id,original_id))`,
		`CREATE TABLE IF NOT EXISTS shop_pricing_rules(scope text NOT NULL,target text NOT NULL,method text NOT NULL,steps jsonb NOT NULL,PRIMARY KEY(scope,target))`,
		`CREATE TABLE IF NOT EXISTS shop_pricing_settings(id int PRIMARY KEY CHECK(id=1),version bigint NOT NULL DEFAULT 0)`,
		`INSERT INTO shop_pricing_settings(id) VALUES(1) ON CONFLICT DO NOTHING`,
		`ALTER TABLE shop_suppliers ADD COLUMN IF NOT EXISTS auto_prices boolean NOT NULL DEFAULT false`,
		`CREATE TABLE IF NOT EXISTS shop_selling_prices(
 product_id bigint NOT NULL REFERENCES shop_offers(product_id) ON DELETE CASCADE,
 blocked boolean NOT NULL DEFAULT false, variant_id bigint NOT NULL DEFAULT 0, tiers jsonb NOT NULL DEFAULT '[]', proposed jsonb NOT NULL DEFAULT '[]',
 state text NOT NULL CHECK(state IN ('pending','review','below','applied','manual')),
 revision bigint NOT NULL, rule_scope text NOT NULL, signature text NOT NULL,PRIMARY KEY(product_id,variant_id))`,
		`CREATE TABLE IF NOT EXISTS shop_offer_sync(product_id bigint PRIMARY KEY REFERENCES shop_offers(product_id) ON DELETE CASCADE, product_revision bigint NOT NULL, stamp text NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS shop_sync_status(supplier text PRIMARY KEY REFERENCES shop_suppliers(supplier) ON DELETE CASCADE, revision bigint NOT NULL, processed bigint NOT NULL, reused bigint NOT NULL, started_at timestamptz NOT NULL, updated_at timestamptz NOT NULL, failed boolean NOT NULL DEFAULT false)`,
		`CREATE INDEX IF NOT EXISTS shop_offer_selection ON shop_offers(supplier,enabled,revision)`,
		`CREATE INDEX IF NOT EXISTS shop_offer_category ON shop_offers(inherited_category)`,
		`CREATE INDEX IF NOT EXISTS shop_offer_brand ON shop_offers(inherited_brand)`,
	} {
		if _, err := conn.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
