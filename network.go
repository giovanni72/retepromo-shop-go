package main

import (
	"context"
	"crypto/rand"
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
	"app/internal/shops"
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
	network, err := shops.New(ctx, env, openShop)
	if err != nil {
		return err
	}
	defer network.Close()
	services.From(admin.Context(ctx)).Network = network
	cfg := central.Config().Server
	server := http.Server{Addr: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), Handler: network.Handler(central), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		deadline, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return server.Shutdown(deadline)
	}
}

func openShop(ctx context.Context, env *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
	adminOptions := bootstrap.AdminOptions()
	adminOptions.Env = env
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
	workerOptions.Env = env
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
		Handler: catalogimport.SharedImages(shop, archive, shop.Context), Close: closeAll, Completed: svc.SetupComplete.Load,
		Issue: func(ctx context.Context) (string, error) {
			return adminsetup.IssueCode(admin.Context(ctx))
		},
		Configure: func(ctx context.Context, code string, s shops.Store, a shops.Assistance) (int64, string, error) {
			ctx = admin.Context(ctx)
			password := rand.Text()
			err := adminsetup.Complete(ctx, code, adminsetup.Installation{
				Owner:     adminsetup.Owner{Name: a.OwnerName, Email: s.Email, Password: password, Locale: a.Primary},
				StoreName: s.Name,
				Languages: shoplocale.Languages{Primary: a.Primary, Italian: a.Primary == "it" || a.Bilingual, English: a.Primary == "en" || a.Bilingual},
				Demo:      a.Demo,
			})
			if err != nil {
				return 0, "", err
			}
			id, err := db.Table("users").WhereEq("email", s.Email).Value[int64](db.Writer(ctx), "id")
			if err != nil {
				return 0, "", err
			}
			svc.SetupComplete.Store(true)
			return id, password, nil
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
