package platform

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/bootstrap"
	"app/internal/deploymentdb"
	"app/internal/sharedcatalog"
	"app/support/catalogimport"
	"app/support/tenancy"
)

func Run(ctx context.Context, env *config.Env, args []string) error {
	if len(args) > 0 && (args[0] == "catalog:process-imports" || args[0] == "catalog:init" || args[0] == "catalog:import-koala") {
		return catalogCommand(ctx, env, args)
	}
	if len(args) == 1 && args[0] == "platform:signup" {
		return serveSignup(ctx, env)
	}
	if len(args) == 1 && args[0] == "platform:panel" {
		return servePanel(ctx, env)
	}
	r, err := Open(env)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := env.Err(); err != nil {
		return err
	}
	needsCatalog := len(args) == 0 || args[0] == "platform:operator" || args[0] == "serve" || args[0] == "tenant:reconcile" || args[0] == "tenant:restore" || args[0] == "tenant:schedule" || args[0] == "tenant:sync"
	if addr := env.String("CATALOG_READER_URL", ""); needsCatalog && addr != "" {
		r.catalog, err = sharedcatalog.Open(ctx, addr, false)
		if err != nil {
			return err
		}
		defer r.catalog.Close()
	}
	if len(args) == 1 && args[0] == "tenant:sync" {
		workers := env.Int("TENANT_SYNC_WORKERS", 3)
		if err := env.Err(); err != nil {
			return err
		}
		return r.syncStores(ctx, workers)
	}
	if len(args) == 1 && args[0] == "platform:operator" {
		if dsn := env.String("CATALOG_EDITOR_URL", ""); dsn != "" {
			reader, e := deploymentdb.Address(env.String("CATALOG_READER_URL", ""), "reader")
			editor, e2 := deploymentdb.Address(dsn, "editor")
			if e != nil || e2 != nil || reader.Host != editor.Host || reader.Path != editor.Path || reader.User.Username() == editor.User.Username() {
				return errors.New("configurazione editor catalogo non valida")
			}
			r.editor, err = sharedcatalog.OpenEditor(ctx, dsn)
			if err != nil {
				return err
			}
			defer r.editor.Close()
			r.feeds = strings.Fields(env.String("CATALOG_IMPORT_SUPPLIERS", ""))
		}
		return r.serveOperator(ctx, env)
	}
	if len(args) == 0 {
		return r.serve(ctx, env, nil)
	}
	if args[0] == "serve" {
		return r.serve(ctx, env, args[1:])
	}
	if len(args) > 0 && strings.HasPrefix(args[0], "sales:") {
		return r.sales(ctx, env, args)
	}
	result, err := r.command(ctx, args, env.String("PLATFORM_PROVISION_URL", ""), env.String("SHOP_RECOVERY_BIN", ""))
	if err != nil {
		return err
	}
	if result == nil {
		return nil
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func (r *Registry) command(ctx context.Context, args []string, admin, bin string) (any, error) {
	invalid := errors.New("comando SaaS o argomenti non validi, consultare docs/saas-fase-2.md")
	if len(args) == 1 {
		switch args[0] {
		case "tenant:init":
			return nil, r.Init(ctx)
		case "tenant:list":
			return r.stores(ctx)
		}
	}
	if len(args) == 2 && args[0] == "tenant:create" {
		return r.Create(ctx, args[1], admin)
	}
	if len(args) < 2 || !storeID.MatchString(args[1]) {
		return nil, invalid
	}
	cmd := args[0]
	if cmd == "tenant:backup" || cmd == "tenant:restore" {
		if len(args) != 3 {
			return nil, invalid
		}
	} else if len(args) != 2 {
		return nil, invalid
	}
	s, err := r.ByID(ctx, args[1])
	if err != nil {
		return nil, err
	}
	switch cmd {
	case "tenant:reconcile":
		if err := r.reconcile(ctx, s); err != nil {
			return nil, err
		}
		return nil, r.runStore(ctx, s, "tenant:reconcile")
	case "tenant:status":
		return s, nil
	case "tenant:suspend":
		return r.change(ctx, s, "suspended")
	case "tenant:maintenance":
		return r.change(ctx, s, "maintenance")
	case "tenant:activate":
		return r.change(ctx, s, "active")
	case "tenant:work", "tenant:schedule", "tenant:setup-code":
		err := r.runStore(ctx, s, cmd)
		if cmd == "tenant:schedule" && r.catalog != nil {
			now := time.Now().UTC()
			if syncErr := r.syncEvents(ctx, s, now.Hour() == 0 && now.Minute() == 0); syncErr != nil {
				return nil, errors.Join(err, syncErr)
			}
			if !r.dedicatedSync {
				err = errors.Join(err, r.runStore(ctx, s, "tenant:reconcile"))
			}
		}
		return nil, err
	case "tenant:migrate", "tenant:backup", "tenant:restore":
		if s.State != "maintenance" {
			return nil, errors.New("mettere il negozio in manutenzione")
		}
		lock, err := r.lease(ctx, s, true)
		if err != nil {
			return nil, err
		}
		defer releaseLease(lock)
		if cmd == "tenant:migrate" {
			return s, r.schema(ctx, s, true)
		}
		return r.recoverStore(ctx, s, cmd, args[2], admin, bin)
	}
	return nil, invalid
}

func (r *Registry) runStore(ctx context.Context, s Store, cmd string) error {
	return r.withStore(ctx, s, func(ctx context.Context, app *laravel.App) error {
		args := []string{"queue:work", "--max-jobs=1", "--stop-when-empty"}
		if cmd == "tenant:schedule" {
			args = []string{"schedule:run"}
		}
		if cmd == "tenant:setup-code" {
			args = []string{"admin:setup-code"}
		}

		if cmd == "tenant:reconcile" {
			return catalogimport.RefreshOffers(sharedcatalog.WithReader(app.Context(ctx), r.catalog))
		}
		return app.Call(ctx, console.New(os.Stdin, os.Stdout, os.Stderr), args...)
	})
}

func (r *Registry) withStore(ctx context.Context, s Store, run func(context.Context, *laravel.App) error) error {
	if s.State != "active" || s.Expired {
		return errors.New("negozio non attivo")
	}
	lock, err := r.lease(ctx, s, false)
	if err != nil {
		return err
	}
	defer releaseLease(lock)
	settings, err := r.settings(s)
	if err != nil {
		return err
	}
	opts := bootstrap.QueueWorkerOptions()
	opts.Env = config.NewEnv(settings)
	app, err := laravel.New(opts)
	if err != nil {
		return err
	}
	defer app.Close()
	defer app.WaitBackground(context.Background())
	ctx = tenancy.WithStore(ctx, tenancy.TenantContext{ID: s.ID, Origin: settings["APP_URL"]})
	return run(ctx, app)
}

func (r *Registry) serve(ctx context.Context, env *config.Env, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := flags.Int("port", 8000, "porta HTTP locale")
	if err := flags.Parse(args); err != nil {
		return err
	}
	limit := env.Int("TENANT_POOL_LIMIT", 6)
	if *port < 1 || *port > 65535 || flags.NArg() != 0 || limit < 1 || limit > 100 {
		return errors.New("porta o limite pool non valido")
	}
	if err := env.Err(); err != nil {
		return err
	}
	if err := r.checkReader(ctx, env); err != nil {
		return err
	}
	g := &gateway{registry: r, limit: limit, stores: map[string]*pair{}}
	srv := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: g, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 2 * time.Minute, IdleTimeout: 60 * time.Second, WriteTimeout: 3 * time.Minute}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	ticks := time.NewTicker(2 * time.Second)
	defer ticks.Stop()
	defer g.sweep(context.Background(), true)
	for {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return srv.Shutdown(context.Background())
		case <-ticks.C:
			g.sweep(ctx, false)
		}
	}
}

func (r *Registry) checkReader(ctx context.Context, env *config.Env) error {
	var safe bool
	err := r.conn.Pool().QueryRowContext(ctx, `SELECT NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
 AND has_table_privilege('platform_stores','SELECT') AND NOT has_table_privilege('platform_stores','INSERT,UPDATE,DELETE,TRUNCATE') FROM pg_roles WHERE rolname=current_user`).Scan(&safe)
	if err != nil || !safe || env.String("PLATFORM_PROVISION_URL", "") != "" || env.String("CATALOG_WRITER_URL", "") != "" || env.String("CATALOG_EDITOR_URL", "") != "" {
		return errors.New("il server richiede accesso in sola lettura al registro senza credenziali di provisioning")
	}
	return nil
}
