package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/bootstrap"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/adminsetup"
	"app/support/catalogimport"
	"app/support/media"
	"app/support/shoplocale"
)

func serveNetwork(env *config.Env, central, admin *laravel.App) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	network, err := newShopNetwork(ctx, env, admin)
	if err != nil {
		return err
	}
	defer network.Close()
	services.From(admin.Context(ctx)).Network = network
	pools := shops.Pools{"web": db.From(central.Context(ctx)).Pool(), "admin": db.From(admin.Context(ctx)).Pool()}
	network.ConfigureCentralPools(pools)
	go network.LogTraffic(ctx, pools)
	cfg := central.Config().Server
	server := http.Server{Addr: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), Handler: network.Handler(central), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case <-network.Lost():
		_ = server.Close()
		return errors.New("connessione esclusiva al registro SaaS persa")
	case err = <-done:
		return err
	case <-ctx.Done():
		deadline, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return server.Shutdown(deadline)
	}
}

func openShop(ctx context.Context, env *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
	return openShopWithCatalog(ctx, env, first, report, nil)
}

func openShopWithCatalog(ctx context.Context, env *config.Env, first bool, report *shops.DatabaseReport, catalogue *services.CentralCatalog) (*shops.Instance, error) {
	backgroundLimit := env.Int("SHOP_BACKGROUND_POOL", min(4, env.Int("DB_MAX_CONNECTIONS", 4)))
	backgroundEnv := env.With(map[string]string{"DB_MAX_CONNECTIONS": strconv.Itoa(backgroundLimit)})
	adminOptions := bootstrap.AdminOptions()
	adminOptions.Env = backgroundEnv
	access := &initialAccessLimit{}
	adminOptions.Users = []laravel.UserProvider{laravel.Users[models.User](access)}
	admin, err := laravel.New(adminOptions)
	if err != nil {
		return nil, err
	}
	options := bootstrap.ShopOptions()
	options.Env = env
	bootstrap.MountAdmin(&options, admin)
	shop, err := laravel.New(options)
	if err != nil {
		admin.Close()
		return nil, err
	}
	workerOptions := bootstrap.QueueWorkerOptions()
	workerOptions.Env = backgroundEnv
	worker, err := laravel.New(workerOptions)
	if err != nil {
		admin.Close()
		shop.Close()
		return nil, err
	}
	life, cancel := context.WithCancel(context.Background())
	var tasks sync.WaitGroup
	closeAll := func() {
		cancel()
		tasks.Wait()
		deadline, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		for _, app := range []*laravel.App{worker, admin, shop} {
			_ = app.WaitBackground(deadline)
			_ = app.Close()
		}
	}
	if err = upgradeShop(ctx, shop, env, first, report); err != nil {
		closeAll()
		return nil, err
	}
	adminContext := admin.Context(life)
	completed, err := adminsetup.Completed(adminContext)
	if err != nil {
		closeAll()
		return nil, errors.New("stato installazione non disponibile")
	}
	svc := services.From(adminContext)
	allowed := svc.ModuleCentral != nil
	if catalogue != nil {
		svc.Central = catalogue
		svc.CatalogAssigned = func() bool { return allowed }
		svc.ModuleCentral = catalogue.Client
	}
	svc.SetupComplete.Store(completed)
	run := func(app *laravel.App, args ...string) {
		tasks.Go(func() {
			for life.Err() == nil {
				err := app.Call(life, console.New(nil, io.Discard, io.Discard), args...)
				if life.Err() != nil || errors.Is(err, context.Canceled) {
					return
				}
				slog.Warn("Riavvio servizio negozio", "shop", env.String("MANAGED_SHOP", ""), "command", args[0])
				select {
				case <-life.Done():
					return
				case <-time.After(5 * time.Second):
				}
			}
		})
	}
	archive := media.SharedArchive{Root: filepath.Join(filepath.Dir(filepath.Dir(env.String("CATALOG_MEDIA_ROOT", ""))), "shared-catalog")}
	return &shops.Instance{
		SetInitial: access.set,
		SMTPReady:  func(ctx context.Context) bool { _, err := svc.SMTP.TestRevision(admin.Context(ctx)); return err == nil },
		Pools:      shops.Pools{"web": db.From(shop.Context(life)).Pool(), "admin": db.From(adminContext).Pool(), "worker": db.From(worker.Context(life)).Pool()},
		SetStripe: func(client *shopmodules.PaymentClient) {
			for _, app := range []*laravel.App{admin, shop, worker} {
				services.From(app.Context(life)).SetShopStripe(client)
			}
		},
		Handler: catalogimport.SharedImages(shop, archive, shop.Context), Close: closeAll, Completed: svc.SetupComplete.Load,
		Issue: func(ctx context.Context) (string, error) {
			return adminsetup.IssueCode(admin.Context(ctx))
		},
		Configure: func(ctx context.Context, code string, s shops.Store, a shops.Assistance, password string) (int64, error) {
			ctx = admin.Context(ctx)
			err := adminsetup.Complete(ctx, code, adminsetup.Installation{
				Owner:     adminsetup.Owner{Name: a.OwnerName, Email: s.Email, Password: password, Locale: a.Primary},
				StoreName: s.Name,
				Languages: shoplocale.Languages{Primary: a.Primary, Italian: a.Primary == "it" || a.Bilingual, English: a.Primary == "en" || a.Bilingual},
				Demo:      a.Demo,
			})
			if err != nil {
				return 0, err
			}
			id, err := db.Table("users").WhereEq("email", s.Email).Value[int64](db.Writer(ctx), "id")
			if err != nil {
				return 0, err
			}
			svc.SetupComplete.Store(true)
			return id, nil
		},
		CheckAccess: func(ctx context.Context, s shops.Store, password string, replace bool) (bool, error) {
			return adminaccess.CheckSetupAccess(admin.Context(ctx), s.Email, s.AssistedOwnerID, password, replace)
		},
		Pending: func(ctx context.Context, s shops.Store) (bool, error) {
			return adminaccess.PendingHandover(admin.Context(ctx), s.Email, s.AssistedOwnerID)
		},
		Handover: func(ctx context.Context, s shops.Store) (string, error) {
			return adminaccess.IssueHandover(admin.Context(ctx), s.Email, s.AssistedOwnerID)
		},
		Start: func() {
			queues := "default"
			if services.From(worker.Context(life)).Koala.ModuleEnabled() {
				queues += ",koala"
			}
			run(worker, "queue:work", "--queue="+queues, "--concurrency=2")
			run(shop, "schedule:work")
		},
	}, nil
}

func newShopNetwork(ctx context.Context, env *config.Env, admin *laravel.App) (*shops.Network, error) {
	catalogue := &services.CentralCatalog{Client: services.From(admin.Context(ctx)).ModuleCentral, Context: admin.Context, Source: catalogimport.CentralSource{
		MediaRoot: env.String("CATALOG_MEDIA_ROOT", "storage/app/private/catalog-media"),
		Archive:   media.SharedArchive{Root: filepath.Join(env.String("SHOPS_ROOT", ""), "shared-catalog")},
	}}
	return shops.NewServing(ctx, env, func(ctx context.Context, shopEnv *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
		return openShopWithCatalog(ctx, shopEnv, first, report, catalogue)
	})
}

type initialAccessLimit struct {
	models.AdminUsers
	mu      sync.RWMutex
	owner   int64
	expires time.Time
}

func (l *initialAccessLimit) set(id int64, expires time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.owner = id
	l.expires = expires
}
func (l *initialAccessLimit) allowed(u *models.User) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return u == nil || u.ID != l.owner || u.AdminAccessVersion != 0 || l.expires.IsZero() || time.Now().Before(l.expires)
}
func (l *initialAccessLimit) FindForLogin(ctx context.Context, email string) (*models.User, error) {
	u, e := l.AdminUsers.FindForLogin(ctx, email)
	if !l.allowed(u) {
		return nil, e
	}
	return u, e
}
func (l *initialAccessLimit) Find(ctx context.Context, id string) (*models.User, error) {
	u, e := l.AdminUsers.Find(ctx, id)
	if !l.allowed(u) {
		return nil, e
	}
	return u, e
}
