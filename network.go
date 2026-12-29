package main

import (
	"context"
	"errors"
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

	"go.laravel.com/db"

	"app/bootstrap"
	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/adminsetup"
	"app/support/catalogimport"
	"app/support/checkout"
	"app/support/errorjournal"
	"app/support/media"
	"app/support/shoplocale"
)

func runService(run func() error) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("panic nel servizio del negozio")
		}
	}()
	return run()
}

func serveNetwork(env *config.Env, central, admin *laravel.App, renderer *shops.Renderer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	network, err := newShopNetwork(ctx, env, admin)
	if err != nil {
		return err
	}
	defer network.Close()
	network.SendInvitation = func(ctx context.Context, email, name, link string, handover bool) error {
		ctx = admin.Context(ctx)
		return services.From(ctx).SMTP.SendShopInvitation(ctx, email, name, link, handover)
	}
	if err := network.SplitCentral(&shops.CatalogGate{Cookie: adminaccess.PreviewCookie, Check: func(ctx context.Context, token string) *shops.CatalogOperator {
		name, edit, ok := adminaccess.CatalogAccess(admin.Context(ctx), token)
		if !ok {
			return nil
		}
		return &shops.CatalogOperator{Name: name, CanEdit: edit}
	}}); err != nil {
		return err
	}
	if env.Bool("SHOPS_NODE_UPDATES", false) {
		network.UpdateNode = func(ctx context.Context, p *releaseagent.Proposal) (*releaseagent.Proposal, error) {
			scope := admin.Context(ctx)
			updates := services.From(scope).Updates
			if p != nil {
				return nil, updates.Approve(scope, *p)
			}
			if err := updates.Refresh(scope); err != nil {
				return nil, err
			}
			v, e := updates.Status(scope)
			return v.Approval, e
		}
	}
	if env.Bool("SHOPS_NODE_AGENT", false) || env.String("SHOPS_GATEWAY_MAP") != "" {
		closeAgent, e := network.Local().ListenAgent(ctx)
		if e != nil {
			return e
		}
		defer closeAgent()
	}
	if err = network.ConfigureGateway(env.String("SHOPS_GATEWAY_MAP"), env.String("SHOPS_GATEWAY_RELOAD"), env.String("SHOPS_GATEWAY_ADDRESSES")); err != nil {
		return err
	}
	if err = network.ConfigureAgents(env.String("SHOPS_NODE_ALIASES")); err != nil {
		return err
	}
	network.WatchInstalled(env.String("VPS_PROFILES"))
	network.CoordinatePayments()
	if env.Bool("SHOPS_CATALOG_FEED", false) {
		c := centralSource(ctx, env, admin)
		if c.Upstream != nil {
			return errors.New("origine catalogo circolare")
		}
		path := env.String("SHOPS_CATALOG_FEED_SOCKET")
		if path == "" {
			path = filepath.Join(env.String("SHOPS_ROOT"), "feed.sock")
		}
		closeFeed, e := c.ListenFeed(path)
		if e == nil && env.String("SHOPS_CATALOG_FEED_SOCKET") != "" {
			if err := os.Chmod(path, 0660); err != nil {
				closeFeed()
				return err
			}
		}
		if e != nil {
			return e
		}
		defer closeFeed()
	}
	if err := network.RefreshBranding(admin.Context(ctx)); err != nil {
		return err
	}
	catalogServices := services.From(central.Context(ctx))
	network.CatalogConfigurator = func(ctx context.Context) bool { return catalogServices.ConfiguratorReady(central.Context(ctx)) }
	network.CentralRenderer(renderer)
	services.From(admin.Context(ctx)).Network = network
	pools := shops.Pools{"web": db.From(central.Context(ctx)).Pool(), "admin": db.From(admin.Context(ctx)).Pool()}
	network.ConfigureCentralPools(pools)
	network.StartAIWarmup()
	go network.LogTraffic(ctx, pools)
	cfg := central.Config().Server
	server := http.Server{Addr: net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), Handler: network.Handler(central), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 15 * time.Minute, WriteTimeout: 35 * time.Minute, IdleTimeout: 2 * time.Minute}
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
	options := bootstrap.ShopOptions()

	if env.Bool("SHOP_TRUST_PROXY") {
		bootstrap.TrustReleaseProxy(&adminOptions)
		bootstrap.TrustReleaseProxy(&options)
	}
	writer := errorjournal.New(env).Start()
	opened := false
	if writer != nil {
		defer func() {
			if !opened {
				writer.Close()
			}
		}()
		adminOptions.LogHandler = bootstrap.WithErrorJournal(writer)
		options.LogHandler = adminOptions.LogHandler
	}
	adminOptions.Env = backgroundEnv
	access := &initialAccessLimit{}
	adminOptions.Users = []laravel.UserProvider{laravel.Users[models.User](access)}
	admin, err := laravel.New(adminOptions)
	if err != nil {
		return nil, err
	}
	options.Env = env
	shop, err := laravel.New(options)
	if err != nil {
		admin.Close()
		return nil, err
	}
	err = upgradeShop(ctx, shop, env, first, report)
	if err == nil && first {
		err = adminaccess.InitializeShopRoles(shop.Context(ctx))
		if err != nil {
			report.Failure = "Configurazione iniziale dei ruoli amministrativi non riuscita."
		}
	}
	if err == nil && first {
		err = checkout.InitializeDefaults(shop.Context(ctx))
		if err != nil {
			report.Failure = "Configurazione iniziale del checkout non riuscita."
		}
	}
	_ = shop.Close()
	if err == nil {
		err = shops.PrepareConfirmations(ctx, env)
	}
	if err != nil {
		admin.Close()
		return nil, err
	}
	life, cancel := context.WithCancel(context.Background())
	proc := newShopProcess(life, env, admin)
	proc.access = access
	closeAll := func() {
		cancel()
		proc.wait()
		deadline, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_ = admin.WaitBackground(deadline)
		_ = admin.Close()
		if writer != nil {
			writer.Close()
		}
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
	proc.setupDone = func() { svc.SetupComplete.Store(true) }
	if svc.Managed && svc.Central != nil {
		proc.catalog = svc.CatalogHandler(admin.Context)
	}
	management := db.From(adminContext).Pool()
	management.SetMaxOpenConns(1)
	management.SetMaxIdleConns(0)
	opened = true
	return &shops.Instance{
		BindActivity: func(report func(int64, string)) { proc.activity = report },
		SetInitial:   access.set,
		SMTPReady:    func(ctx context.Context) bool { _, err := svc.SMTP.TestRevision(admin.Context(ctx)); return err == nil },
		Pools:        shops.Pools{"management": management},
		SetPayPal: func(client *shopmodules.PaymentClient) {
			svc.SetShopPayPal(client)
			proc.spec.PayPal = client.TenantConnection()
		},
		SetStripe: func(client *shopmodules.PaymentClient) {
			svc.SetShopStripe(client)
			proc.spec.Stripe = client.TenantConnection()
		},
		Handler: proc, Close: closeAll, Completed: svc.SetupComplete.Load,
		Invite: func(ctx context.Context, s shops.Store) (string, error) {
			if s.AssistedOwnerID > 0 {
				return adminaccess.IssueHandoverFor(admin.Context(ctx), s.Email, s.AssistedOwnerID, shops.InvitationLifetime)
			}
			return adminsetup.IssueFor(admin.Context(ctx), shops.InvitationLifetime)
		},
		Issue: func(ctx context.Context) (string, error) {
			return adminsetup.IssueCode(admin.Context(ctx))
		},
		Configure: func(ctx context.Context, code string, s shops.Store, a shops.Assistance, password string) (int64, error) {
			ctx = admin.Context(ctx)
			templates, _ := svc.InformationTemplates(ctx)
			err := adminsetup.Complete(ctx, code, adminsetup.Installation{
				InformationTemplates: templates,
				Managed:              true, Assisted: true, Owner: adminsetup.Owner{Name: a.OwnerName, Email: s.Email, Password: password, Locale: a.Primary},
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
		Revoke: func(ctx context.Context) error { return adminaccess.RevokeSupport(admin.Context(ctx)) },
		Delivered: func(ctx context.Context, id int64) (bool, error) {
			return db.Table("users").WhereEq("id", id).Where("admin_access_version", ">", 0).Exists(db.Writer(admin.Context(ctx)))
		},
		Support: func(ctx context.Context, actor int64, back string) (string, error) {
			return adminaccess.IssueSupport(admin.Context(ctx), actor, back)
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
		Matches: proc.matches, Start: proc.start, Prepare: proc.prepare, Available: proc.online.Load, ChildStats: proc.stats,
	}, nil
}

func newShopNetwork(ctx context.Context, env *config.Env, admin *laravel.App) (*shops.Network, error) {
	catalogue := centralSource(ctx, env, admin)
	network, err := shops.NewServing(ctx, env, func(ctx context.Context, shopEnv *config.Env, first bool, report *shops.DatabaseReport) (*shops.Instance, error) {
		return openShopWithCatalog(ctx, shopEnv, first, report, catalogue)
	})
	if err != nil {
		return nil, err
	}
	network.SearchClient = func(ctx context.Context) *shopmodules.AIClient {
		scope := admin.Context(ctx)
		svc := services.From(scope)
		if !svc.AIReady(scope) {
			return nil
		}
		return svc.ModuleAI
	}
	return network, nil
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
func (l *initialAccessLimit) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	return l.FindForLogin(ctx, email)
}
func (l *initialAccessLimit) Find(ctx context.Context, id string) (*models.User, error) {
	u, e := l.AdminUsers.Find(ctx, id)
	if !l.allowed(u) && !adminaccess.SupportsOwner(ctx, u) {
		return nil, e
	}
	return u, e
}

func centralSource(ctx context.Context, env *config.Env, admin *laravel.App) *services.CentralCatalog {
	catalogue := &services.CentralCatalog{Client: services.From(admin.Context(ctx)).ModuleCentral, Context: admin.Context, Source: catalogimport.CentralSource{
		MediaRoot: env.String("CATALOG_MEDIA_ROOT", "storage/app/private/catalog-media"),
		Archive:   media.SharedArchive{Root: filepath.Join(env.String("SHOPS_ROOT"), "shared-catalog")},
	}}
	if socket := env.String("SHOPS_CATALOG_UPSTREAM"); socket != "" {
		catalogue.Upstream = services.RemoteCatalog(socket)
	}
	return catalogue
}
