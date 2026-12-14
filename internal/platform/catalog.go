package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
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
	if args[0] != "catalog:import-koala" || len(args) != 3 {
		return errors.New("uso: catalog:import-koala FILE ID_OPERAZIONE")
	}
	info, err := os.Lstat(args[1])
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 1<<20 {
		return errors.New("serve un file JSON privato (0600)")
	}
	data, err := os.ReadFile(args[1])
	var feed sharedcatalog.Feed
	if err != nil || json.Unmarshal(data, &feed) != nil || feed.Database.TLSMode != "verify_identity" || (feed.Files.TLSMode != "required" && feed.Files.TLSMode != "implicit") {
		return errors.New("configurazione Koala non valida, verificare TLS")
	}
	d, f := feed.Database, feed.Files
	source := koalasource.Settings{Host: d.Host, Port: d.Port, Database: d.Database, Username: d.Username, TLSMode: d.TLSMode, LanguageID: d.LanguageID, Currency: feed.Currency}
	files := koalasource.FTPSettings{Host: f.Host, Port: f.Port, Username: f.Username, TLSMode: f.TLSMode, RootDirectory: f.RootDirectory, TimeoutSeconds: f.TimeoutSeconds, Passive: f.Passive}
	if source.Check() != "" || files.Check() != "" {
		return errors.New("parametri database o file Koala non validi")
	}
	root := env.String(shopmodules.RootEnv, "")
	if root == "" {
		return errors.New("modulo Koala non configurato")
	}
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.ID != shopmodules.Koala || !entry.Enabled {
			continue
		}
		if _, err := shopmodules.VerifyEntry(root, entry); err != nil {
			return err
		}
		connector, err := shopmodules.NewKoalaClient(root, entry)
		if err != nil {
			return err
		}
		if err = connector.Ready(ctx); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 6*time.Hour)
		defer cancel()
		rev, err := c.Import(ctx, connector, feed, args[2])
		if err != nil {
			return err
		}
		fmt.Println(rev)
		return nil
	}
	return errors.New("modulo Koala non disponibile")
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
	defer lock.Close(context.Background())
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
