package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/bootstrap"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/catalogimport"
	"app/support/errorjournal"
	"app/support/media"
)

const ownerHeader = "X-Retepromo-Internal-Owner"
const expiryHeader = "X-Retepromo-Internal-Expiry"

type runtimeReport struct {
	Pools   map[string]sql.DBStats
	Modules []string
	Running bool
}

type runtimeConfig struct {
	Catalog string
	Env     map[string]string
	PayPal  *shopmodules.TenantConnection
	Stripe  *shopmodules.TenantConnection
	Socket  string
}

func runShopRuntime() error {
	var spec runtimeConfig
	in := json.NewDecoder(os.Stdin)
	if in.Decode(&spec) != nil || spec.Env["MANAGED_SHOP"] == "" || spec.Socket == "" {
		return errors.New("configurazione del processo negozio assente")
	}
	env := config.NewEnv(spec.Env)
	life, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	options, workerOptions := bootstrap.ShopOptions(), bootstrap.QueueWorkerOptions()
	options.Env = env
	adminOptions := bootstrap.AdminOptions()
	access := &initialAccessLimit{}
	adminOptions.Users = []laravel.UserProvider{laravel.Users[models.User](access)}
	workerOptions.Env = env.With(map[string]string{"DB_MAX_CONNECTIONS": strconv.Itoa(env.Int("SHOP_BACKGROUND_POOL", 4))})
	adminOptions.Env = workerOptions.Env
	if env.Bool("SHOP_TRUST_PROXY") {
		bootstrap.TrustReleaseProxy(&adminOptions)
		bootstrap.TrustReleaseProxy(&options)
	}
	if writer := errorjournal.New(env).Start(); writer != nil {
		defer writer.Close()
		options.LogHandler = bootstrap.WithErrorJournal(writer)
		workerOptions.LogHandler = options.LogHandler
		adminOptions.LogHandler = options.LogHandler
	}
	shop, err := bootstrap.NewServer(options)
	if err != nil {
		return err
	}
	defer shop.Close()

	worker, err := laravel.New(workerOptions)
	if err != nil {
		return err
	}
	defer worker.Close()
	admin, err := laravel.New(adminOptions)
	if err != nil {
		return err
	}
	defer admin.Close()
	if spec.Catalog != "" {
		services.From(admin.Context(life)).Central = services.RemoteCatalog(spec.Catalog)
		services.From(shop.Context(life)).Central = services.RemoteCatalog(spec.Catalog)
	}
	bootstrap.BindPreview(admin.Context, shop.Context(life))
	bootstrap.BindKoalaQueue(admin.Context(life), shop.Context(life))
	pools := map[string]*sql.DB{"admin": db.From(admin.Context(life)).Pool(), "web": db.From(shop.Context(life)).Pool(), "worker": db.From(worker.Context(life)).Pool()}
	if idle := env.Int("SHOPS_DB_IDLE_SECONDS"); idle > 0 {
		for _, p := range pools {
			p.SetConnMaxIdleTime(time.Duration(idle) * time.Second)
		}
	}
	if spec.PayPal != nil {
		client := spec.PayPal.Client()
		for _, app := range []*laravel.App{shop, worker, admin} {
			services.From(app.Context(life)).SetShopPayPal(client)
		}
	}
	if spec.Stripe != nil {
		client := spec.Stripe.Client()
		for _, app := range []*laravel.App{shop, worker, admin} {
			services.From(app.Context(life)).SetShopStripe(client)
		}
	}
	listener, err := net.Listen("unix", spec.Socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	out := json.NewEncoder(os.Stdout)
	adminServices := services.From(admin.Context(life))
	workerServices := services.From(worker.Context(life))
	webServices := services.From(shop.Context(life))
	state := runtimeReport{}
	var active atomic.Int32
	var started sync.WaitGroup
	if adminServices.CentralEnabled() {
		state.Modules = append(state.Modules, shopmodules.CentralCatalog)
	}
	if workerServices.Koala.ModuleEnabled() && adminServices.Koala.ModuleEnabled() {
		state.Modules = append(state.Modules, shopmodules.Koala)
	}
	if webServices.Configurator.External() && adminServices.ModuleConfigurator != nil {
		state.Modules = append(state.Modules, shopmodules.Configurator)
	}
	state.Modules = append(state.Modules, webServices.PaymentModules()...)
	report := func() error {
		stats := make(map[string]sql.DBStats, len(pools))
		for name, pool := range pools {
			stats[name] = pool.Stats()
		}
		state.Pools = stats
		state.Running = active.Load() == 2
		return out.Encode(state)
	}
	if err = report(); err != nil {
		return err
	}
	var start bool
	if in.Decode(&start) != nil || !start {
		return nil
	}
	// The input pipe closes when the parent exits, including an unexpected exit.
	go func() { var stop bool; _ = in.Decode(&stop); cancel() }()
	var tasks sync.WaitGroup
	run := func(app *laravel.App, args ...string) {
		started.Add(1)
		tasks.Go(func() {
			first := true
			for {
				active.Add(1)
				if first {
					started.Done()
					first = false
				}
				err := runService(func() error { return app.Call(life, console.New(nil, io.Discard, io.Discard), args...) })
				active.Add(-1)
				if err != nil && life.Err() == nil {
					laravel.Report(app.Context(life), err)
				}
				if life.Err() != nil || errors.Is(err, context.Canceled) {
					return
				}
				slog.Warn("Riavvio servizio negozio", "shop", env.String("MANAGED_SHOP"), "command", args[0])
				select {
				case <-life.Done():
					return
				case <-time.After(5 * time.Second):
				}
			}
		})
	}
	archive := media.SharedArchive{Root: filepath.Join(filepath.Dir(filepath.Dir(env.String("CATALOG_MEDIA_ROOT"))), "shared-catalog")}

	queues := "default"
	if services.From(worker.Context(life)).Koala.ModuleEnabled() {
		queues += ",koala"
	}
	run(worker, "queue:work", "--queue="+queues, "--concurrency=2")
	run(shop, "schedule:work")

	services.From(admin.Context(life)).SharedPhotos = archive
	storefront := catalogimport.SharedImages(shop, archive, shop.Context)
	server := http.Server{ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = r.Header.Get(peerHeader)
		r.Header.Del(peerHeader)
		owner, e1 := strconv.ParseInt(r.Header.Get(ownerHeader), 10, 64)
		expires, e2 := strconv.ParseInt(r.Header.Get(expiryHeader), 10, 64)
		r.Header.Del(ownerHeader)
		r.Header.Del(expiryHeader)
		if e1 != nil || e2 != nil {
			http.Error(w, "invalid peer", 400)
			return
		}
		if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
			access.set(owner, time.Unix(expires, 0).UTC())
			admin.ServeHTTP(w, r)
			return
		}
		storefront.ServeHTTP(w, r)
	})}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	started.Wait()
	if err = report(); err != nil {
		cancel()
	}
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	for life.Err() == nil {
		select {
		case <-life.Done():
		case err = <-stopped:
			cancel()
		case <-tick.C:
			if err = report(); err != nil {
				cancel()
			}
		}
	}
	deadline, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	_ = server.Shutdown(deadline)
	tasks.Wait()
	_ = admin.WaitBackground(deadline)
	_ = shop.WaitBackground(deadline)
	_ = worker.WaitBackground(deadline)
	return err
}
