package shops

import (
	"context"
	"crypto/hmac"
	"crypto/rand"

	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.laravel.com/config"

	"app/internal/mediaquota"
	"app/internal/releaseagent"
	"app/internal/releaseproxy"
	"app/internal/shopmodules"
	"app/internal/storagebox"
	"app/support/shoplocale"
)

const Name = "Retepromo Go SaaS"

type Assistance struct {
	OwnerName string
	Primary   string
	Bilingual bool
	Demo      bool
}

type DatabaseReport struct {
	ManualOnly bool     `json:"-"`
	Migrations []string `json:"migrations,omitempty"`
	CheckedAt  string   `json:"checkedAt"`
	Applied    int      `json:"applied"`
	Added      int      `json:"added"`
	Next       string   `json:"next,omitempty"`
	Failure    string   `json:"failure,omitempty"`
	Backup     string   `json:"backup,omitempty"`
}

type Store struct {
	contractPending  bool
	limitsPending    bool
	OverLimit        bool       `json:"overLimit,omitempty"`
	PlanAnomaly      string     `json:"planAnomaly,omitempty"`
	SendInvite       bool       `json:"sendInvite,omitempty"`
	InviteExpiry     *time.Time `json:"inviteExpiry,omitempty"`
	hold             string
	placementAttempt string
	NodeID           string       `json:"nodeId"`
	Generation       int64        `json:"generation"`
	Contract         Contract     `json:"contract"`
	Commercial       string       `json:"commercial"`
	CreatedAt        time.Time    `json:"createdAt"`
	DeliveredAt      *time.Time   `json:"deliveredAt,omitempty"`
	SSRMode          string       `json:"ssrMode"`
	Rendering        RenderStatus `json:"rendering"`
	Storefront       string       `json:"storefront"`
	previousKeys     []byte
	assistedSecret   []byte
	HealthAt         string `json:"healthAt,omitempty"`
	SMTPReady        bool   `json:"smtpReady"`

	PayPalSandboxWebhook string `json:"paypalSandboxWebhook,omitempty"`
	paypal               []byte
	PayPalConfigured     bool `json:"paypalConfigured"`
	PayPalPackageBlocked bool `json:"paypalPackageBlocked,omitempty"`
	PayPalUnavailable    bool `json:"paypalUnavailable,omitempty"`
	stripe               []byte
	StripeConfigured     bool           `json:"stripeConfigured"`
	StripePackageBlocked bool           `json:"stripePackageBlocked,omitempty"`
	StripeUnavailable    bool           `json:"stripeUnavailable,omitempty"`
	Revision             int64          `json:"revision"`
	Removal              string         `json:"removal,omitempty"`
	Reference            string         `json:"reference"`
	Database             DatabaseReport `json:"database"`
	AssistedOwnerID      int64          `json:"-"`
	Status               string         `json:"status"`
	ID                   string         `json:"-"`
	Domain               string         `json:"domain"`
	Name                 string         `json:"name"`
	Email                string         `json:"email"`
	Modules              []string       `json:"modules"`
	URL                  string         `json:"url"`
}

type Instance struct {
	Matches       func(context.Context, []string, bool) bool
	Invite        func(context.Context, Store) (string, error)
	paymentBridge string
	load          *ShopLoad
	health        healthSample
	BindActivity  func(func(int64, string))
	Prepare       func(context.Context) error
	Available     func() bool
	ChildStats    func() map[string]sql.DBStats
	SetInitial    func(int64, time.Time)
	SMTPReady     func(context.Context) bool
	requests      requestGroup
	Pools         Pools
	traffic       *traffic
	SetPayPal     func(*shopmodules.PaymentClient)
	paypalClient  *shopmodules.PaymentClient
	SetStripe     func(*shopmodules.PaymentClient)
	stripeClient  *shopmodules.PaymentClient
	Completed     func() bool
	http.Handler
	Configure   func(context.Context, string, Store, Assistance, string) (int64, error)
	Revoke      func(context.Context) error
	Delivered   func(context.Context, int64) (bool, error)
	Support     func(context.Context, int64, string) (string, error)
	CheckAccess func(context.Context, Store, string, bool) (bool, error)
	Pending     func(context.Context, Store) (bool, error)
	Handover    func(context.Context, Store) (string, error)
	Issue       func(context.Context) (string, error)
	Start       func()
	Close       func()
}

type Factory func(context.Context, *config.Env, bool, *DatabaseReport) (*Instance, error)

type Network struct {
	manual              manualOperation
	wal                 atomic.Pointer[WALStatus]
	box                 atomic.Pointer[BoxStatus]
	catalogModel        string
	CatalogConfigurator func(context.Context) bool
	searchCache         searchCache
	SearchClient        func(context.Context) *shopmodules.AIClient
	cleanupWake         chan struct{}
	SendInvitation      func(ctx context.Context, email, name, link string, handover bool) error
	thresholds          thresholds
	cpu                 cpuMonitor
	UpdateNode          func(context.Context, *releaseagent.Proposal) (*releaseagent.Proposal, error)
	gateway             DomainRouter
	profiles            map[string]Remote
	members             atomic.Pointer[map[string]Remote]
	membership          sync.RWMutex
	life                context.Context
	cancel              context.CancelFunc
	lost                chan struct{}
	tasks               sync.WaitGroup
	lease, guard        *pgx.Conn
	registry            *pgxpool.Pool
	openings            chan struct{}
	locks               map[string]*domainLock
	retries             map[string]time.Time
	paymentMu           sync.Mutex
	connections         paymentQueue
	satellite           bool
	remotePlansDisabled bool
	paymentsDisabled    bool
	paymentPilots       []string

	isolate                                                bool
	trustedProxy, secureCookie, skipBackup, disableJournal bool
	journalDays                                            int
	startRenderer                                          bool
	ssrTimeout                                             string
	centralCost                                            int
	provisions                                             map[string]*provisionTask

	management                           sync.RWMutex
	limits                               poolLimits
	ssrURL                               string
	settings                             map[string]runtimeOptions
	centralTraffic                       *traffic
	release                              string
	central                              *url.URL
	surfaces                             *centralSites
	paypalSandboxTunnel                  string
	provision                            *url.URL
	root, key, moduleRoot                string
	centralDSN, centralMedia, backupHome string
	recoveryDSN, recoveryRoot            string
	repository                           vault
	managedVault                         atomic.Pointer[vault]
	catalog                              atomic.Pointer[catalogVersion]
	account                              storagebox.Manager
	accountMu                            sync.Mutex
	vaultReady                           chan struct{}
	open                                 Factory
	mu                                   sync.RWMutex
	dueMu                                sync.Mutex
	dueRetries                           map[string]dueRetry
	stores                               map[string]Store
	sites                                map[string]*Instance
}

var suffix = regexp.MustCompile("^[a-z]{2,63}$")
var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var identifier = regexp.MustCompile("^shop_[a-f0-9]{24}$")
var ErrTaken = errors.New("dominio già assegnato")
var ErrDomain = errors.New("dominio non valido")

func Domain(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	parts := strings.Split(host, ".")
	if len(host) > 253 || len(parts) < 2 || net.ParseIP(host) != nil || !suffix.MatchString(parts[len(parts)-1]) {
		return "", ErrDomain
	}
	for _, part := range parts {
		if !label.MatchString(part) {
			return "", ErrDomain
		}
	}
	return host, nil
}

func New(ctx context.Context, env *config.Env, open Factory) (*Network, error) {
	return start(ctx, env, open, false, nil)
}
func NewServing(ctx context.Context, env *config.Env, open Factory) (*Network, error) {
	return start(ctx, env, open, true, nil)
}
func start(ctx context.Context, env *config.Env, open Factory, async bool, maintenance func(context.Context, *Network) error) (*Network, error) {
	limits, err := readPoolLimits(env)
	if err != nil {
		return nil, err
	}
	settings, err := readRuntime(env)
	if err != nil {
		return nil, err
	}
	days, err := strconv.Atoi(env.String("SHOPS_TRANSFER_RETENTION_DAYS", "30"))
	if err != nil || days != 0 && (days < 7 || days > 3650) {
		return nil, errors.New("SHOPS_TRANSFER_RETENTION_DAYS deve essere 0 o compreso tra 7 e 3650")
	}
	limit, err := strconv.Atoi(env.String("SHOPS_CENTRAL_CONCURRENCY", "24"))
	if err != nil || limit < 0 || limit > 10000 {
		return nil, errors.New("SHOPS_CENTRAL_CONCURRENCY non valido")
	}
	origin, err := url.Parse(env.String("APP_URL"))
	if err != nil || origin.Hostname() == "" || (origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" || (origin.Scheme != "https" && origin.Scheme != "http") || origin.User != nil {
		return nil, errors.New("APP_URL centrale non valido")
	}
	provision, err := url.Parse(env.String("SHOPS_PROVISION_URL"))
	if err != nil || provision.Hostname() == "" || provision.User == nil || (provision.Scheme != "postgres" && provision.Scheme != "postgresql") || provision.Path == "" {
		return nil, errors.New("SHOPS_PROVISION_URL non valido")
	}
	centralDB, err := url.Parse(env.String("DB_WRITE_URL", env.String("DATABASE_URL")))
	if err != nil || centralDB.Host != provision.Host || centralDB.Path != provision.Path || centralDB.User == nil || centralDB.User.Username() == "" || centralDB.User.Username() == provision.User.Username() {
		return nil, errors.New("SHOPS_PROVISION_URL deve indicare lo stesso database centrale con un ruolo dedicato")
	}
	for k := range provision.Query() {
		if k != "sslmode" && k != "sslrootcert" {
			return nil, errors.New("parametro PostgreSQL non ammesso")
		}
	}
	root := env.String("SHOPS_ROOT")
	key := env.String("SHOPS_KEY")
	if !filepath.IsAbs(root) || len(key) < 32 || key == env.String("APP_KEY") {
		return nil, errors.New("servono SHOPS_ROOT assoluta e SHOPS_KEY indipendente di almeno 32 caratteri")
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if info, e := os.Lstat(root); e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("directory negozi non privata")
	}
	skipBackup := env.Bool("SHOPS_SKIP_LOCAL_BACKUP")
	if skipBackup && (origin.Scheme != "http" || (origin.Hostname() != "localhost" && !net.ParseIP(origin.Hostname()).IsLoopback())) {
		return nil, errors.New("SHOPS_SKIP_LOCAL_BACKUP richiede HTTP su loopback")
	}
	isolation := env.String("SHOPS_ISOLATION", "linux")
	if isolation != "linux" && !(isolation == "development" && origin.Scheme == "http" && (origin.Hostname() == "localhost" || net.ParseIP(origin.Hostname()).IsLoopback() || strings.HasSuffix(origin.Hostname(), ".test"))) {
		return nil, errors.New("SHOPS_ISOLATION richiede linux oppure development su HTTP locale")
	}
	threshold := thresholds{env.Int("SHOPS_ALERT_CPU", 85), env.Int("SHOPS_ALERT_RAM", 85), env.Int("SHOPS_ALERT_DISK", 85), env.Int("SHOPS_ALERT_STORES", 90)}
	for _, value := range []int{threshold.cpu, threshold.ram, threshold.disk, threshold.shops} {
		if value < 5 || value > 100 {
			return nil, errors.New("soglie VPS richieste tra 5 e 100")
		}
	}
	n := &Network{
		catalogModel:        env.String("SHOPS_CATALOG_AI_MODEL"),
		thresholds:          threshold,
		isolate:             isolation == "linux",
		trustedProxy:        env.String(releaseproxy.ConfigEnv) != "",
		secureCookie:        origin.Scheme == "https" || env.Bool("SESSION_SECURE_COOKIE"),
		skipBackup:          skipBackup,
		journalDays:         env.Int("ERROR_JOURNAL_MAX_FILES", 30),
		disableJournal:      !env.Bool("ERROR_JOURNAL_ENABLED", true),
		startRenderer:       env.Bool("SHOPS_SSR_AUTOSTART", true),
		ssrTimeout:          env.String("SHOPS_SSR_TIMEOUT_MS", "1200"),
		satellite:           env.Bool("SHOPS_NODE_AGENT", false) && env.String("SHOPS_GATEWAY_MAP") == "",
		paymentPilots:       env.List("SHOPS_OWNER_PAYMENTS_DOMAINS"),
		remotePlansDisabled: env.Bool("SHOPS_DISABLE_REMOTE_PLANS", false),
		paymentsDisabled:    env.Bool("SHOPS_DISABLE_OWNER_PAYMENTS", false),
		paypalSandboxTunnel: env.String("SHOPS_PAYPAL_SANDBOX_TUNNEL"),
		recoveryDSN:         env.String("SHOPS_RECOVERY_DATABASE_URL"), recoveryRoot: env.String("SHOPS_RECOVERY_MEDIA_ROOT"),
		backupHome: env.String("SHOPS_BACKUP_HOME"), centralDSN: centralDB.String(), centralMedia: env.String("CATALOG_MEDIA_ROOT"),
		central: origin, settings: settings, limits: limits,
		ssrURL:         env.String("INERTIA_SSR_URL", "http://127.0.0.1:13714"),
		centralTraffic: newTraffic(limit),
		cleanupWake:    make(chan struct{}, 1),
		provision:      provision, root: root, key: key,
		moduleRoot: env.String("SHOP_MODULE_ROOT"), open: open,
		stores: map[string]Store{}, sites: map[string]*Instance{},
	}
	if err := env.Err(); err != nil {
		return nil, err
	}
	n.repository = storagebox.FromSettings(func(key string) string { return env.String(key) })
	if n.repository.URL == "" && (n.repository.PasswordFile != "" || n.repository.Node != "" || n.repository.Scratch != "" || n.repository.SSHConfig != "") {
		return nil, ErrBackup
	}
	if id := env.String("SHOPS_STORAGE_NODE"); id != "" {
		if n.repository.URL != "" || n.backupHome == "" || root != filepath.Join(n.backupHome, "shops") || n.moduleRoot != filepath.Join(n.backupHome, "modules") {
			return nil, ErrBackup
		}
		n.account = storagebox.Manager{Node: id, Home: n.backupHome}
		_, v, e := n.account.Active()
		if e != nil {
			return nil, ErrBackup
		}
		n.repository = v
		n.vaultReady = make(chan struct{}, 1)
	}
	n.life, n.cancel = context.WithCancel(ctx)
	n.lost = make(chan struct{})
	n.openings = make(chan struct{}, 3)
	n.retries = make(map[string]time.Time)
	n.provisions = make(map[string]*provisionTask)
	n.centralCost = env.Int("DB_MAX_CONNECTIONS", 10)
	n.centralCost += env.Int("DB_MAX_CONNECTIONS", 10)
	if limits.admin > 0 {
		n.centralCost = env.Int("DB_MAX_CONNECTIONS", 10) + limits.admin
	}
	started := false
	defer func() {
		if !started {
			n.Close()
		}
	}()
	if err := n.acquire(ctx); err != nil {
		return nil, err
	}
	registry := n.registry
	if n.limits.budget < 0 {
		if err := registry.QueryRow(ctx, "SELECT greatest(1,(current_setting('max_connections')::int-current_setting('superuser_reserved_connections')::int-coalesce(current_setting('reserved_connections',true)::int,0))*3/4)").Scan(&n.limits.budget); err != nil {
			return nil, err
		}
	}
	var dedicated bool
	if err = registry.QueryRow(ctx, "SELECT NOT rolsuper AND rolcreatedb AND rolcreaterole FROM pg_roles WHERE rolname=current_user").Scan(&dedicated); err != nil || !dedicated {
		return nil, errors.New("serve un ruolo dedicato CREATEDB CREATEROLE senza superuser")
	}
	if err = n.migrateRegistry(ctx, centralDB.User.Username()); err != nil {
		return nil, err
	}
	if err = n.verifyKey(ctx); err != nil {
		return nil, err
	}
	if maintenance != nil {
		return nil, maintenance(ctx, n)
	}
	if _, err = registry.Exec(ctx, `UPDATE managed_manual_backup SET state='interrupted',stage='Riavvio del nodo. Controllare lo storico prima di riprovare' WHERE state='running';
 UPDATE managed_backups SET finished_at=now() WHERE finished_at IS NULL`); err != nil {
		return nil, err
	}
	n.Local().cleanTransport()
	rows, err := registry.Query(ctx, "SELECT domain,id,name,email,CASE WHEN coalesce(array_ndims(modules),1)=1 THEN CASE WHEN array_position(modules,NULL) IS NULL THEN modules END END,assisted_owner_id,removal,stripe_credentials,paypal_credentials,module_revision,assisted_secret,previous_keys,storefront,ssr_mode,contract,created_at,delivered_at,node_id,assignment_generation,hold FROM public.managed_shops WHERE node_id='local'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Store
		if err = rows.Scan(&s.Domain, &s.ID, &s.Name, &s.Email, &s.Modules, &s.AssistedOwnerID, &s.Removal, &s.stripe, &s.paypal, &s.Revision, &s.assistedSecret, &s.previousKeys, &s.Storefront, &s.SSRMode, &s.Contract, &s.CreatedAt, &s.DeliveredAt, &s.NodeID, &s.Generation, &s.hold); err != nil {
			return nil, err
		}
		if domain, e := Domain(s.Domain); s.Modules == nil || e != nil || domain != s.Domain || !identifier.MatchString(s.ID) || strings.EqualFold(s.Domain, origin.Hostname()) {
			slog.Error("Riga registro isolata", "domain", s.Domain)
			continue
		}
		s.PayPalConfigured = len(s.paypal) > 0
		s.StripeConfigured = len(s.stripe) > 0
		s.Reference = n.reference(s.ID)
		s.URL = n.origin(s.Domain)
		n.stores[s.Domain] = s
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	snapshot := make([]Store, 0, len(n.stores))
	for _, s := range n.stores {
		if s.Removal == "" && s.hold == "" {
			snapshot = append(snapshot, s)
		}
	}
	boot := func() { n.startStores(snapshot) }
	started = true
	if async && (n.repository.URL != "" || n.vaultReady != nil) {
		initial := n.vaultReady != nil || env.Bool("SHOPS_BACKUP_INITIAL_FULL")
		n.tasks.Go(func() {
			if n.repository.URL == "" {
				select {
				case <-n.life.Done():
					return
				case <-n.vaultReady:
				}
			}
			n.tasks.Go(func() { n.monitorCritical("registry") })
			n.tasks.Go(func() { n.monitorCritical("database") })
			n.monitorVault(n.currentVault(), initial)
		})
	}
	n.tasks.Go(n.monitorCPU)
	n.tasks.Go(n.monitorResources)
	n.tasks.Go(n.monitor)
	n.tasks.Go(n.retryFailed)
	n.tasks.Go(n.trackDeliveries)
	n.tasks.Go(n.applyDueContracts)
	n.connections.init()
	n.tasks.Go(n.processPayments)
	n.tasks.Go(n.monitorHealth)
	if async {
		n.tasks.Go(boot)
		if days != 0 {
			n.tasks.Go(func() { n.monitorTransferArchives(days) })
		}
		n.tasks.Go(n.monitorQueues)
	} else {
		boot()
	}
	return n, nil
}

func (n *Network) openSafely(ctx context.Context, env *config.Env, first bool, report *DatabaseReport) (site *Instance, err error) {
	defer func() {
		if recover() != nil {
			report.ManualOnly = true
			err = errors.New("errore imprevisto di apertura")
		}
	}()
	return n.open(ctx, env, first, report)
}

func (n *Network) ownerPayments(domain string) bool {
	return !n.paymentsDisabled && (len(n.paymentPilots) == 0 || slices.Contains(n.paymentPilots, domain))
}

func (n *Network) initialize(ctx context.Context, s *Store, first bool) (*Instance, error) {
	return n.initializeWithPolicy(ctx, s, first, s.Contract)
}

func (n *Network) initializeWithPolicy(ctx context.Context, s *Store, first bool, policy Contract) (*Instance, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	s.Database = DatabaseReport{}
	previous, err := n.previous(s.ID, s.previousKeys)
	if err != nil {
		s.Database.ManualOnly = true
		s.Database.Failure = "Archivio delle chiavi applicative non leggibile."
		return nil, err
	}
	bridge := ""
	if n.ownerPayments(s.Domain) {
		bridge = rand.Text()
	}
	if n.renderEnabled(*s) {
		n.ensureRenderer(ctx)
	}
	env, renderer, err := OpenRenderer(n.environment(*s).With(map[string]string{"SHOP_PAYMENT_BRIDGE": bridge, "SHOP_DECRYPT_KEYS": previous}))
	if err != nil {
		return nil, err
	}
	if n.currentVault().URL != "" {
		ctx = context.WithValue(ctx, upgradeDestination{}, n.destination())
	}
	site, err := n.openSafely(ctx, env, first, &s.Database)
	if site == nil {
		renderer.Close()
		if err == nil {
			err = errors.New("istanza del negozio mancante")
		}
	} else {
		site.paymentBridge = bridge
		if site.BindActivity != nil {
			domain := s.Domain
			site.BindActivity(func(actor int64, action string) { n.Record(domain, actor, action, "") })
		}
		closeSite := site.Close
		site.Close = func() { defer renderer.Close(); closeSite() }
		if s.AssistedOwnerID > 0 && site.SetInitial != nil {
			a, e := n.access(*s)
			if e != nil {
				site.Close()
				s.Database.ManualOnly = true
				s.Database.Failure = "Credenziali assistite non disponibili."
				return nil, ErrDomain
			}
			site.SetInitial(s.AssistedOwnerID, a.Expires)
		}
		n.limits.configureIdle(site.Pools)
		site.traffic = newTraffic(n.options(s.Domain).Concurrency)
		site.traffic.renderer = renderer
	}
	s.PayPalUnavailable = false
	if err == nil && s.PayPalConfigured && slices.Contains(s.Modules, shopmodules.PayPal) {
		s.PayPalUnavailable = n.connectPayPal(ctx, *s, site) != nil
	}
	s.StripeUnavailable = false
	if err == nil && s.StripeConfigured && slices.Contains(s.Modules, shopmodules.Stripe) {
		s.StripeUnavailable = n.connectStripe(ctx, *s, site) != nil
	}
	if err == nil && site != nil && site.Prepare != nil {
		before := *s
		before.Contract = policy
		err = n.initResourceLimits(ctx, before)
		if err == nil {
			err = mediaquota.Init(ctx, env.String("CATALOG_MEDIA_ROOT"), policy.QuotaMiB)
		}
		if err == nil {
			err = site.Prepare(ctx)
		}
		if err != nil {
			site.Close()
			site = nil
		}
	}
	s.Database.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	if err != nil && s.Database.Failure == "" {
		s.Database.Failure = "Avvio del negozio non riuscito."
	}
	return site, err
}

func (n *Network) origin(domain string) string {
	if port := n.central.Port(); port != "" {
		domain = net.JoinHostPort(domain, port)
	}
	return n.central.Scheme + "://" + domain
}

func (n *Network) Panel() []Store {
	n.mu.RLock()
	now := time.Now().UTC()
	today, cutoff := now.Format(time.DateOnly), now.AddDate(0, 0, 30).Format(time.DateOnly)
	stores := make([]Store, 0, len(n.stores))
	for _, s := range n.stores {
		s.Status = "unavailable"
		if site := n.sites[s.Domain]; site != nil && (site.Available == nil || site.Available()) {
			s.Status = "setup"
			if site.Completed() {
				s.Status = "active"
				if s.AssistedOwnerID > 0 {
					s.Status = "assisted"
				}
			}
			s.HealthAt = site.health.at
			s.SMTPReady = site.health.smtp
			if site.health.at != "" && site.paypalClient != nil {
				s.PayPalUnavailable = site.health.paypal
				s.PayPalPackageBlocked = site.health.paypalBlocked
			}
			if site.health.at != "" && site.stripeClient != nil {
				s.StripeUnavailable = site.health.stripe
				s.StripePackageBlocked = site.health.blocked
			}
		}
		s.PayPalSandboxWebhook = n.sandboxWebhook(s.Domain)
		s.Commercial = s.Contract.state(today, cutoff)
		s.Rendering = n.renderStatus(s)
		stores = append(stores, s)
	}
	n.mu.RUnlock()
	slices.SortFunc(stores, func(a, b Store) int { return strings.Compare(a.Domain, b.Domain) })
	return stores
}
func (n *Network) CentralRenderer(renderer *Renderer) { n.centralTraffic.renderer = renderer }

func (n *Network) Handler(central http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Domain selection and both Laravel surfaces must use the same authority.
		r.Header.Del("X-Forwarded-Host")
		r.Header.Del(shopmodules.VisionHeader)
		host := strings.ToLower(r.Host)
		if backofficePath(r) && ((n.surfaces != nil && host == "admin."+n.surfaces.base) || (n.surfaces == nil && strings.EqualFold(host, n.central.Host))) {
			n.backoffice(w, r, n.centralTraffic, central, n.CatalogAISettings)
			return
		}
		if n.surfaces != nil && n.surfaces.dispatch(w, r, central, n.centralTraffic) {
			return
		}
		if strings.EqualFold(host, n.central.Host) {
			n.centralTraffic.serve(w, r, central)
			return
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		n.mu.RLock()
		site := n.sites[host]
		store, known := n.stores[host]
		if site != nil {
			site.requests.begin()
			defer site.requests.Done()
		}
		n.mu.RUnlock()
		if !known || n.origin(host) != n.central.Scheme+"://"+strings.ToLower(r.Host) {
			http.Error(w, "Dominio non configurato", http.StatusMisdirectedRequest)
			return
		}
		if site == nil {
			http.Error(w, "Negozio non disponibile", http.StatusServiceUnavailable)
			return
		}
		if store.Storefront != "" && !serviceRequest(r) {
			w.Header().Set("Cache-Control", "no-store")
			message := "Negozio temporaneamente non disponibile."
			if store.Storefront == "maintenance" {
				message = "Negozio in manutenzione. Riprova più tardi."
				w.Header().Set("Retry-After", "600")
			}
			http.Error(w, message, http.StatusServiceUnavailable)
			return
		}
		if _, path := shoplocale.Split(r.URL.Path); strings.HasPrefix(path, "/assistant/") {
			if !n.assistantEnabled(store) || !n.assistantReady(r.Context(), func(ctx context.Context) (AISettings, error) { return n.searchSettings(ctx, store) }) {
				http.NotFound(w, r)
				return
			}
		}
		if backofficePath(r) {
			if !n.searchEnabled(store) || store.hold != "" || store.Removal != "" {
				http.NotFound(w, r)
				return
			}
			n.backoffice(w, r, site.traffic, site, func(ctx context.Context) (AISettings, error) { return n.searchSettings(ctx, store) })
			return
		}
		if r.URL.Path == "/ai-search" || r.URL.Path == ConversationPath {
			if !n.searchEnabled(store) || store.hold != "" || store.Removal != "" {
				http.NotFound(w, r)
				return
			}
			n.searchRequest(w, r, searchTarget{
				key: store.ID, origin: n.origin(store.Domain), assistant: n.assistantEnabled(store),
				settings: func(ctx context.Context) (AISettings, error) { return n.searchSettings(ctx, store) },
			}, site.traffic, site)
			return
		}
		if r.URL.Path == PaymentConnectionPath && (r.Method == http.MethodGet || r.Method == http.MethodPost) {
			n.paymentRequest(w, r, store, site)
			return
		}
		site.traffic.serve(w, r, site)
	})
}

func (n *Network) Close() {
	n.manual.Lock()
	n.mu.Lock()
	if n.cancel != nil {
		n.cancel()
	}
	n.mu.Unlock()
	n.manual.Unlock()
	n.tasks.Wait()
	if n.lease != nil {
		defer n.lease.Close(context.Background())
	}
	if n.guard != nil {
		defer n.guard.Close(context.Background())
	}
	if n.registry != nil {
		defer n.registry.Close()
	}
	n.management.Lock()
	defer n.management.Unlock()
	n.mu.Lock()
	sites := n.sites
	n.sites = nil
	n.mu.Unlock()
	var closing sync.WaitGroup
	for _, site := range sites {
		closing.Go(func() { <-site.requests.idle(); site.Close() })
	}
	closing.Wait()
}

func (n *Network) reference(id string) string {
	return hex.EncodeToString(n.secret(id, "management-reference")[:16])
}

func (n *Network) secret(id, purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(n.key))
	mac.Write([]byte(purpose + ":" + id))
	return mac.Sum(nil)
}

func (n *Network) environment(s Store) *config.Env {
	opts := n.options(s.Domain)
	ssr := n.renderEnabled(s)
	database := *n.provision
	database.Path = "/" + s.ID
	database.RawPath = ""
	database.User = url.UserPassword(s.ID, hex.EncodeToString(n.secret(s.ID, "postgres")))
	values := map[string]string{
		"APP_ENV": "production", "APP_NAME": s.Name, "APP_URL": s.URL,
		"APP_KEY":      "base64:" + base64.StdEncoding.EncodeToString(n.secret(s.ID, "app")),
		"DATABASE_URL": database.String(), "DB_MAX_CONNECTIONS": strconv.Itoa(opts.Pool),
		"SHOP_BACKGROUND_POOL": strconv.Itoa(opts.BackgroundPool),
		"CATALOG_MEDIA_ROOT":   filepath.Join(n.root, s.ID, "media"),
		"MANAGED_SHOP":         s.ID, "SHOP_OWNER_EMAIL": s.Email,
		"SHOP_AI_ASSISTANT":    strconv.FormatBool(n.assistantEnabled(s)),
		"SHOP_AI_SEARCH":       strconv.FormatBool(n.searchEnabled(s)),
		"SHOP_ALLOWED_MODULES": strings.Join(difference(effectiveModules(s), []string{shopmodules.Assistant}), ","),
		"SESSION_DRIVER":       "database", "CACHE_STORE": "database", "QUEUE_CONNECTION": "database",
		"MAIL_MAILER": "log", "INERTIA_SSR": strconv.FormatBool(ssr), "OTEL_SDK_DISABLED": "true",
	}
	if ssr && n.ssrURL != "" {
		values["INERTIA_SSR_URL"] = n.ssrURL
	}
	values["SHOP_ISOLATE"] = strconv.FormatBool(n.isolate)
	values["SHOP_PARALLELISM"] = strconv.Itoa(opts.Parallelism)
	values["SHOP_MEMORY_MIB"] = strconv.Itoa(opts.MemoryMiB)
	values["SHOPS_DB_IDLE_SECONDS"] = strconv.Itoa(n.limits.idleSeconds)

	if n.trustedProxy {
		values["SHOP_TRUST_PROXY"] = "true"
	}
	if n.secureCookie {
		values["SESSION_SECURE_COOKIE"] = "true"
	}
	if n.journalDays > 0 {
		values["ERROR_JOURNAL_MAX_FILES"] = strconv.Itoa(n.journalDays)
	}
	if n.disableJournal {
		values["ERROR_JOURNAL_ENABLED"] = "false"
	}
	if n.ssrTimeout != "" {
		values["SHOPS_SSR_TIMEOUT_MS"] = n.ssrTimeout
	}
	if !n.skipBackup || n.currentVault().URL != "" {
		values["SHOP_DATABASE_BACKUPS"] = filepath.Join(n.root, s.ID, "backups")
	}
	if len(s.Modules) > 0 {
		values["SHOP_MODULE_ROOT"] = n.moduleRoot
	}
	return config.NewEnv(values)
}

func (n *Network) Issue(ctx context.Context, domain, reference string) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference {
		return "", ErrDomain
	}
	return site.Issue(ctx)
}

func (n *Network) SetupAccess(ctx context.Context, domain, reference string, replace bool) (string, string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || s.AssistedOwnerID <= 0 {
		return "", "", ErrDomain
	}
	return n.reveal(ctx, site, s, replace)
}

func (n *Network) Handover(ctx context.Context, domain, reference string) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || s.AssistedOwnerID == 0 {
		return "", ErrDomain
	}
	return site.Handover(ctx, s)
}

func (n *Network) Support(ctx context.Context, domain, reference string, actor int64) (string, error) {
	token, err := n.supportToken(ctx, domain, reference, actor, n.origin(n.central.Hostname())+"/admin/shops")
	if err != nil {
		return "", err
	}
	return n.origin(domain) + "/admin/support#" + token, nil
}
func (n *Network) supportToken(ctx context.Context, domain, reference string, actor int64, back string) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || s.Removal != "" || !site.Completed() || (site.Available != nil && !site.Available()) {
		return "", ErrDomain
	}
	token, err := site.Support(ctx, actor, back)
	if err != nil {
		return "", err
	}
	return token, nil
}
