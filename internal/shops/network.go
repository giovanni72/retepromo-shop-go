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
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.laravel.com/config"

	"app/internal/mediaquota"
	"app/internal/releaseproxy"
	"app/internal/shopmodules"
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
	NodeID         string     `json:"nodeId"`
	Generation     int64      `json:"generation"`
	Contract       Contract   `json:"contract"`
	Commercial     string     `json:"commercial"`
	CreatedAt      time.Time  `json:"createdAt"`
	DeliveredAt    *time.Time `json:"deliveredAt,omitempty"`
	Storefront     string     `json:"storefront"`
	previousKeys   []byte
	assistedSecret []byte
	HealthAt       string `json:"healthAt,omitempty"`
	SMTPReady      bool   `json:"smtpReady"`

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
	health       healthSample
	BindActivity func(func(int64, string))
	Prepare      func(context.Context) error
	Available    func() bool
	ChildStats   func() map[string]sql.DBStats
	SetInitial   func(int64, time.Time)
	SMTPReady    func(context.Context) bool
	requests     sync.WaitGroup
	Pools        Pools
	traffic      *traffic
	SetStripe    func(*shopmodules.PaymentClient)
	stripeClient *shopmodules.PaymentClient
	Completed    func() bool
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
	life         context.Context
	cancel       context.CancelFunc
	lost         chan struct{}
	tasks        sync.WaitGroup
	lease, guard *pgx.Conn
	registry     *pgxpool.Pool
	openings     chan struct{}
	locks        map[string]*domainLock
	retries      map[string]time.Time
	stripeMu     sync.Mutex

	isolate                                                bool
	trustedProxy, secureCookie, skipBackup, disableJournal bool
	journalDays                                            int
	ssrTimeout                                             string
	centralCost                                            int
	provisions                                             map[string]*provisionTask

	management            sync.RWMutex
	limits                poolLimits
	ssrURL                string
	settings              map[string]runtimeOptions
	centralTraffic        *traffic
	release               string
	central               *url.URL
	provision             *url.URL
	root, key, moduleRoot string
	open                  Factory
	mu                    sync.RWMutex
	stores                map[string]Store
	sites                 map[string]*Instance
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
	n := &Network{
		isolate:        isolation == "linux",
		trustedProxy:   env.String(releaseproxy.ConfigEnv) != "",
		secureCookie:   origin.Scheme == "https" || env.Bool("SESSION_SECURE_COOKIE"),
		skipBackup:     skipBackup,
		journalDays:    env.Int("ERROR_JOURNAL_MAX_FILES", 30),
		disableJournal: !env.Bool("ERROR_JOURNAL_ENABLED", true),
		ssrTimeout:     env.String("SHOPS_SSR_TIMEOUT_MS", "1200"),
		central:        origin, settings: settings, limits: limits,
		ssrURL:         env.String("INERTIA_SSR_URL", "http://127.0.0.1:13714"),
		centralTraffic: newTraffic(limit),
		provision:      provision, root: root, key: key,
		moduleRoot: env.String("SHOP_MODULE_ROOT"), open: open,
		stores: map[string]Store{}, sites: map[string]*Instance{},
	}
	if err := env.Err(); err != nil {
		return nil, err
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
	rows, err := registry.Query(ctx, "SELECT domain,id,name,email,CASE WHEN coalesce(array_ndims(modules),1)=1 THEN CASE WHEN array_position(modules,NULL) IS NULL THEN modules END END,assisted_owner_id,removal,stripe_credentials,module_revision,assisted_secret,previous_keys,storefront,contract,created_at,delivered_at,node_id,assignment_generation FROM public.managed_shops WHERE node_id='local'")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Store
		if err = rows.Scan(&s.Domain, &s.ID, &s.Name, &s.Email, &s.Modules, &s.AssistedOwnerID, &s.Removal, &s.stripe, &s.Revision, &s.assistedSecret, &s.previousKeys, &s.Storefront, &s.Contract, &s.CreatedAt, &s.DeliveredAt, &s.NodeID, &s.Generation); err != nil {
			return nil, err
		}
		if domain, e := Domain(s.Domain); s.Modules == nil || e != nil || domain != s.Domain || !identifier.MatchString(s.ID) || strings.EqualFold(s.Domain, origin.Hostname()) {
			slog.Error("Riga registro isolata", "domain", s.Domain)
			continue
		}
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
		if s.Removal == "" {
			snapshot = append(snapshot, s)
		}
	}
	boot := func() { n.startStores(snapshot) }
	started = true
	n.tasks.Go(n.monitor)
	n.tasks.Go(n.retryFailed)
	n.tasks.Go(n.trackDeliveries)
	n.tasks.Go(n.monitorHealth)
	if async {
		n.tasks.Go(boot)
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

func (n *Network) initialize(ctx context.Context, s *Store, first bool) (*Instance, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	s.Database = DatabaseReport{}
	previous, err := n.previous(s.ID, s.previousKeys)
	if err != nil {
		s.Database.ManualOnly = true
		s.Database.Failure = "Archivio delle chiavi applicative non leggibile."
		return nil, err
	}
	env, renderer, err := OpenRenderer(n.environment(*s).With(map[string]string{"SHOP_DECRYPT_KEYS": previous}))
	if err != nil {
		return nil, err
	}
	site, err := n.openSafely(ctx, env, first, &s.Database)
	if site == nil {
		renderer.Close()
		if err == nil {
			err = errors.New("istanza del negozio mancante")
		}
	} else {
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
	s.StripeUnavailable = false
	if err == nil && slices.Contains(s.Modules, shopmodules.Stripe) {
		s.StripeUnavailable = n.connectStripe(ctx, *s, site) != nil
	}
	if err == nil && site != nil && site.Prepare != nil {
		err = mediaquota.Init(ctx, env.String("CATALOG_MEDIA_ROOT"), s.Contract.QuotaMiB)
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
			if site.health.at != "" && site.stripeClient != nil {
				s.StripeUnavailable = site.health.stripe
				s.StripePackageBlocked = site.health.blocked
			}
		}
		s.Commercial = s.Contract.state(today, cutoff)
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
		host := strings.ToLower(r.Host)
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
			site.requests.Add(1)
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
		site.traffic.serve(w, r, site)
	})
}

func (n *Network) Close() {
	n.mu.Lock()
	if n.cancel != nil {
		n.cancel()
	}
	n.mu.Unlock()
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
		closing.Go(func() { site.requests.Wait(); site.Close() })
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
	ssr := opts.SSR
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
		"SHOP_ALLOWED_MODULES": strings.Join(s.Modules, ","),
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
	if !n.skipBackup {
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

func (n *Network) create(ctx context.Context, s Store, assistance *Assistance, task string, restore *snapshot) (Store, string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	domain, err := Domain(s.Domain)
	if err != nil || strings.EqualFold(domain, n.central.Hostname()) {
		return Store{}, "", ErrDomain
	}
	defer n.lockDomain(domain)()
	s.CreatedAt = time.Now().UTC()
	s.AssistedOwnerID = 0
	s.Removal = ""
	s.Status = "setup"
	s.Domain = domain
	s.URL = n.origin(domain)
	var id [12]byte
	rand.Read(id[:])
	s.ID = "shop_" + hex.EncodeToString(id[:])
	if restore != nil {
		s.ID = restore.ID
		s.Contract = restore.Contract
		if !restore.CreatedAt.IsZero() {
			s.CreatedAt = restore.CreatedAt
		}
		s.DeliveredAt = restore.DeliveredAt
		s.AssistedOwnerID = restore.Owner
		s.stripe = restore.Stripe
		s.previousKeys = restore.Previous
		s.assistedSecret = restore.Initial
		if len(s.stripe) > 0 {
			n.stripeMu.Lock()
			defer n.stripeMu.Unlock()
			keys, e := n.stripeKeys(s)
			if e != nil || n.uniqueStripe(s, &keys) != nil {
				return Store{}, "", ErrStripe
			}
		}
	}
	s.StripeConfigured = len(s.stripe) > 0
	s.Reference = n.reference(s.ID)
	if s.Modules == nil {
		s.Modules = []string{}
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return Store{}, "", errors.New("registro non disponibile")
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(ctx, "SET idle_session_timeout=0"); err != nil {
		return Store{}, "", err
	}
	var locked bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", "shop:"+domain).Scan(&locked); err != nil {
		return Store{}, "", err
	}
	if !locked {
		return Store{}, "", ErrTaken
	}
	var taken bool
	if err = conn.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.managed_shops WHERE domain=$1)", domain).Scan(&taken); err != nil {
		return Store{}, "", err
	}
	if taken {
		return Store{}, "", ErrTaken
	}
	step := func(name string) error {
		if task == "" {
			return nil
		}
		tag, e := conn.Exec(ctx, "UPDATE public.managed_provisioning SET shop_id=$1,step=$2 WHERE token_hash=$3 AND finished_at IS NULL", s.ID, name, task)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return ErrDomain
		}
		return nil
	}
	s.NodeID, s.Generation = "local", 1
	if err = step("preparing"); err != nil {
		return Store{}, "", err
	}
	dir := filepath.Join(n.root, s.ID)
	dirErr := os.Mkdir(dir, 0700)
	if dirErr != nil && !(restore != nil && os.IsExist(dirErr) && privateDir(dir)) {
		return Store{}, "", dirErr
	}
	if err = os.Mkdir(filepath.Join(dir, "media"), 0700); err != nil {
		if dirErr == nil {
			_ = os.Remove(dir)
		}
		return Store{}, "", err
	}
	// CREATE DATABASE cannot run inside a transaction. Compensate only for resources created by this request.
	role, created, published := false, false, false
	var uncertain bool
	var site *Instance
	defer func() {
		if published {
			return
		}
		if site != nil {
			site.Close()
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if uncertain {
			slog.Error("Verificare registrazione prima della pulizia", "shop", s.ID, "domain", domain)
			return
		}
		if created {
			if _, e := conn.Exec(cleanup, "DROP DATABASE "+s.ID); e != nil {
				slog.Error("Verificare database non pubblicato", "shop", s.ID)
				return
			}
		}
		if role {
			if _, e := conn.Exec(cleanup, "DROP ROLE "+s.ID); e != nil {
				slog.Error("Verificare ruolo del negozio non pubblicato", "shop", s.ID)
			}
		}
		_ = os.RemoveAll(filepath.Join(dir, "media"))
		_ = os.RemoveAll(filepath.Join(dir, "media-quota"))
		_ = os.Remove(filepath.Join(dir, "media-usage"))
		if dirErr == nil {
			_ = os.Remove(dir)
		}
	}()
	if _, err = conn.Exec(ctx, "CREATE ROLE "+s.ID+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '"+roleVerifier(n.secret(s.ID, "postgres"))+"'"); err != nil {
		return Store{}, "", errors.New("creazione ruolo fallita")
	}
	role = true
	if err = step("role_created"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "GRANT "+s.ID+" TO CURRENT_USER"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "CREATE DATABASE "+s.ID+" OWNER "+s.ID+" TEMPLATE template0 ENCODING 'UTF8'"); err != nil {
		return Store{}, "", err
	}
	created = true
	if err = step("database_created"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "REVOKE ALL ON DATABASE "+s.ID+" FROM PUBLIC"); err != nil {
		return Store{}, "", err
	}
	if err = step("migrating"); err != nil {
		return Store{}, "", err
	}
	if restore != nil {
		if err = n.loadSnapshot(ctx, s, restore); err != nil {
			return Store{}, "", err
		}
	}
	site, err = n.initialize(ctx, &s, restore == nil)
	if err != nil {
		return Store{}, "", err
	}
	if err = step("configuring"); err != nil {
		return Store{}, "", err
	}
	var code string
	if restore != nil {
		if s.StripeUnavailable {
			return Store{}, "", ErrStripe
		}
	} else {
		code, err = site.Issue(ctx)
	}
	if err != nil {
		return Store{}, "", err
	}
	if assistance != nil {
		a, e := n.newAccess(&s)
		if e != nil {
			return Store{}, "", e
		}
		password := a.Password
		s.AssistedOwnerID, err = site.Configure(ctx, code, s, *assistance, password)
		code = password
		if err != nil {
			return Store{}, "", err
		}
		if site.SetInitial != nil {
			site.SetInitial(s.AssistedOwnerID, a.Expires)
		}
		s.Status = "assisted"
	}
	if err = step("registering"); err != nil {
		return Store{}, "", err
	}
	if err = n.register(ctx, conn, s, task); err != nil {
		// A timeout can hide a successful commit. Never compensate an unknown outcome.
		verify, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		var recorded bool
		if e := n.registry.QueryRow(verify, "SELECT EXISTS(SELECT FROM public.managed_shops WHERE id=$1 AND domain=$2)", s.ID, domain).Scan(&recorded); e != nil || (!recorded && conn.IsClosed()) {
			uncertain = true
			return Store{}, "", err
		}
		if !recorded {
			return Store{}, "", err
		}
	}
	published = true
	site.Start()
	n.mu.Lock()
	n.stores[domain] = s
	n.sites[domain] = site
	n.mu.Unlock()
	return s, code, nil
}

func (n *Network) Support(ctx context.Context, domain, reference string, actor int64) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || s.Removal != "" || !site.Completed() || (site.Available != nil && !site.Available()) {
		return "", ErrDomain
	}
	token, err := site.Support(ctx, actor, n.origin(n.central.Hostname())+"/admin/shops")
	if err != nil {
		return "", err
	}
	return s.URL + "/admin/support#" + token, nil
}
