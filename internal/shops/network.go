package shops

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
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
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.laravel.com/config"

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
	Migrations []string `json:"migrations,omitempty"`
	CheckedAt  string   `json:"checkedAt"`
	Applied    int      `json:"applied"`
	Added      int      `json:"added"`
	Next       string   `json:"next,omitempty"`
	Failure    string   `json:"failure,omitempty"`
	Backup     string   `json:"backup,omitempty"`
}

type Store struct {
	stripe            []byte
	StripeConfigured  bool           `json:"stripeConfigured"`
	StripeUnavailable bool           `json:"stripeUnavailable,omitempty"`
	Revision          int64          `json:"revision"`
	Removal           string         `json:"removal,omitempty"`
	Reference         string         `json:"reference"`
	Database          DatabaseReport `json:"database"`
	AssistedOwnerID   int64          `json:"-"`
	Status            string         `json:"status"`
	ID                string         `json:"-"`
	Domain            string         `json:"domain"`
	Name              string         `json:"name"`
	Email             string         `json:"email"`
	Modules           []string       `json:"modules"`
	URL               string         `json:"url"`
}

type Instance struct {
	requests     sync.WaitGroup
	SetStripe    func(*shopmodules.PaymentClient)
	stripeClient *shopmodules.PaymentClient
	Completed    func() bool
	http.Handler
	Configure   func(context.Context, string, Store, Assistance, string) (int64, error)
	CheckAccess func(context.Context, Store, string, bool) (bool, error)
	Pending     func(context.Context, Store) (bool, error)
	Handover    func(context.Context, Store) (string, error)
	Issue       func(context.Context) (string, error)
	Start       func()
	Close       func()
}

type Factory func(context.Context, *config.Env, bool, *DatabaseReport) (*Instance, error)

type Network struct {
	management            sync.RWMutex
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
	origin, err := url.Parse(env.String("APP_URL", ""))
	if err != nil || origin.Hostname() == "" || (origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" || (origin.Scheme != "https" && origin.Scheme != "http") || origin.User != nil {
		return nil, errors.New("APP_URL centrale non valido")
	}
	provision, err := url.Parse(env.String("SHOPS_PROVISION_URL", ""))
	if err != nil || provision.Hostname() == "" || provision.User == nil || (provision.Scheme != "postgres" && provision.Scheme != "postgresql") || provision.Path == "" {
		return nil, errors.New("SHOPS_PROVISION_URL non valido")
	}
	centralDB, err := url.Parse(env.String("DB_WRITE_URL", env.String("DATABASE_URL", "")))
	if err != nil || centralDB.Host != provision.Host || centralDB.Path != provision.Path || centralDB.User == nil || centralDB.User.Username() == "" || centralDB.User.Username() == provision.User.Username() {
		return nil, errors.New("SHOPS_PROVISION_URL deve indicare lo stesso database centrale con un ruolo dedicato")
	}
	for k := range provision.Query() {
		if k != "sslmode" && k != "sslrootcert" {
			return nil, errors.New("parametro PostgreSQL non ammesso")
		}
	}
	root := env.String("SHOPS_ROOT", "")
	key := env.String("SHOPS_KEY", "")
	if !filepath.IsAbs(root) || len(key) < 32 || key == env.String("APP_KEY", "") {
		return nil, errors.New("servono SHOPS_ROOT assoluta e SHOPS_KEY indipendente di almeno 32 caratteri")
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if info, e := os.Lstat(root); e != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("directory negozi non privata")
	}
	n := &Network{
		central: origin, provision: provision, root: root, key: key,
		moduleRoot: env.String("SHOP_MODULE_ROOT", ""), open: open,
		stores: map[string]Store{}, sites: map[string]*Instance{},
	}
	registry, err := pgxpool.New(ctx, provision.String())
	if err != nil {
		return nil, errors.New("registro negozi non raggiungibile")
	}
	defer registry.Close()
	var dedicated bool
	if err = registry.QueryRow(ctx, "SELECT NOT rolsuper AND rolcreatedb AND rolcreaterole FROM pg_roles WHERE rolname=current_user").Scan(&dedicated); err != nil || !dedicated {
		return nil, errors.New("serve un ruolo dedicato CREATEDB CREATEROLE senza superuser")
	}
	if _, err = registry.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.managed_shops(
 domain text PRIMARY KEY, id text UNIQUE NOT NULL, name text NOT NULL, email text NOT NULL,
 modules text[] NOT NULL, created_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return nil, err
	}
	if _, err = registry.Exec(ctx, "ALTER TABLE public.managed_shops ADD COLUMN IF NOT EXISTS assisted_owner_id bigint NOT NULL DEFAULT 0"); err != nil {
		return nil, err
	}
	if _, err = registry.Exec(ctx, "ALTER TABLE public.managed_shops ADD COLUMN IF NOT EXISTS removal text NOT NULL DEFAULT ''"); err != nil {
		return nil, err
	}
	if err = n.prepareHistory(ctx, registry); err != nil {
		return nil, err
	}
	// The central backup runs as the application role, not the registry owner.
	reader := pgx.Identifier{centralDB.User.Username()}.Sanitize()
	if _, err = registry.Exec(ctx, "GRANT SELECT ON TABLE public.managed_shops, public.managed_shop_history, public.managed_module_history TO "+reader); err != nil {
		return nil, err
	}
	if _, err = registry.Exec(ctx, "GRANT SELECT ON SEQUENCE public.managed_shop_history_id_seq, public.managed_module_history_id_seq TO "+reader); err != nil {
		return nil, err
	}
	rows, err := registry.Query(ctx, "SELECT domain,id,name,email,modules,assisted_owner_id,removal,stripe_credentials,module_revision FROM public.managed_shops")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Store
		if err = rows.Scan(&s.Domain, &s.ID, &s.Name, &s.Email, &s.Modules, &s.AssistedOwnerID, &s.Removal, &s.stripe, &s.Revision); err != nil {
			return nil, err
		}
		if domain, e := Domain(s.Domain); e != nil || domain != s.Domain || !identifier.MatchString(s.ID) || strings.EqualFold(s.Domain, origin.Hostname()) {
			return nil, ErrDomain
		}
		s.StripeConfigured = len(s.stripe) > 0
		s.Reference = n.reference(s.ID)
		s.URL = n.origin(s.Domain)
		n.stores[s.Domain] = s
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	updated := 0
	for _, s := range n.List(ctx) {
		if s.Removal != "" {
			continue
		}
		instance, e := n.reopen(ctx, registry, &s)
		n.stores[s.Domain] = s
		if e != nil {
			slog.Error("Negozio non disponibile", "domain", s.Domain, "fase", s.Database.Failure, "migration", s.Database.Next)
			continue
		}
		if s.Database.Added > 0 {
			updated++
		}
		n.sites[s.Domain] = instance
	}
	slog.Info("Controllo database negozi completato", "totale", len(n.stores), "aggiornati", updated, "errori", len(n.stores)-len(n.sites))
	for _, site := range n.sites {
		site.Start()
	}
	return n, nil
}

func (n *Network) initialize(ctx context.Context, s *Store, first bool) (*Instance, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	s.Database = DatabaseReport{}
	site, err := n.open(ctx, n.environment(*s), first, &s.Database)
	s.StripeUnavailable = false
	if err == nil && slices.Contains(s.Modules, shopmodules.Stripe) {
		s.StripeUnavailable = n.connectStripe(ctx, *s, site) != nil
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

func (n *Network) List(ctx context.Context) []Store {
	n.management.RLock()
	defer n.management.RUnlock()
	n.mu.RLock()
	stores := make([]Store, 0, len(n.stores))
	for _, s := range n.stores {
		s.Status = "unavailable"
		if site := n.sites[s.Domain]; site != nil {
			s.Status = "setup"
			if site.Completed() {
				s.Status = "active"
			}
		}
		stores = append(stores, s)
	}
	n.mu.RUnlock()
	for i, s := range stores {
		if s.Status == "unavailable" {
			continue
		}
		n.mu.RLock()
		site := n.sites[s.Domain]
		n.mu.RUnlock()
		if site.stripeClient != nil {
			stores[i].StripeUnavailable = site.stripeClient.Ready(ctx) != nil
		}
		if s.Status != "active" || s.AssistedOwnerID == 0 {
			continue
		}
		pending, err := site.Pending(ctx, s)
		if err != nil {
			stores[i].Status = "unavailable"
		} else if pending {
			stores[i].Status = "assisted"
		}
	}
	slices.SortFunc(stores, func(a, b Store) int { return strings.Compare(a.Domain, b.Domain) })
	return stores
}

func (n *Network) Handler(central http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if strings.EqualFold(host, n.central.Host) {
			central.ServeHTTP(w, r)
			return
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		n.mu.RLock()
		site := n.sites[host]
		_, known := n.stores[host]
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
		site.ServeHTTP(w, r)
	})
}

func (n *Network) Close() {
	n.management.Lock()
	defer n.management.Unlock()
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, site := range n.sites {
		site.Close()
	}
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
	database := *n.provision
	database.Path = "/" + s.ID
	database.RawPath = ""
	database.User = url.UserPassword(s.ID, hex.EncodeToString(n.secret(s.ID, "postgres")))
	values := map[string]string{
		"APP_ENV": "production", "APP_NAME": s.Name, "APP_URL": s.URL,
		"APP_KEY":      "base64:" + base64.StdEncoding.EncodeToString(n.secret(s.ID, "app")),
		"DATABASE_URL": database.String(), "DB_MAX_CONNECTIONS": "4",
		"CATALOG_MEDIA_ROOT": filepath.Join(n.root, s.ID, "media"),
		"MANAGED_SHOP":       s.ID, "SHOP_OWNER_EMAIL": s.Email,
		"SHOP_ALLOWED_MODULES": strings.Join(s.Modules, ","),
		"SESSION_DRIVER":       "database", "CACHE_STORE": "database", "QUEUE_CONNECTION": "database",
		"MAIL_MAILER": "log", "INERTIA_SSR": "false", "OTEL_SDK_DISABLED": "true",
	}
	if n.central.String() != "http://localhost:8000" && n.central.String() != "http://localhost:8000/" {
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
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference {
		return "", ErrDomain
	}
	return site.Issue(ctx)
}

func (n *Network) initialPassword(id string) string {
	return base64.RawURLEncoding.EncodeToString(n.secret(id, "assisted-login-v1")[:24])
}

func (n *Network) SetupAccess(ctx context.Context, domain, reference string, replace bool) (string, string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || s.AssistedOwnerID <= 0 {
		return "", "", ErrDomain
	}
	password := n.initialPassword(s.ID)
	ready, err := site.CheckAccess(ctx, s, password, replace)
	if err != nil || !ready {
		return "", "", err
	}
	return s.Email, password, nil
}

func (n *Network) Handover(ctx context.Context, domain, reference string) (string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	n.mu.RLock()
	site, s := n.sites[domain], n.stores[domain]
	n.mu.RUnlock()
	if site == nil || s.Reference != reference || s.AssistedOwnerID == 0 {
		return "", ErrDomain
	}
	return site.Handover(ctx, s)
}

func (n *Network) Create(ctx context.Context, s Store, assistance *Assistance) (Store, string, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	domain, err := Domain(s.Domain)
	if err != nil || strings.EqualFold(domain, n.central.Hostname()) {
		return Store{}, "", ErrDomain
	}
	s.AssistedOwnerID = 0
	s.Removal = ""
	s.Status = "setup"
	s.Domain = domain
	s.URL = n.origin(domain)
	var id [12]byte
	rand.Read(id[:])
	s.ID = "shop_" + hex.EncodeToString(id[:])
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
	dir := filepath.Join(n.root, s.ID)
	if err = os.Mkdir(dir, 0700); err != nil {
		return Store{}, "", err
	}
	// CREATE DATABASE cannot run inside a transaction. Compensate only for resources created by this request.
	role, created, published := false, false, false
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
		_ = os.Remove(dir)
	}()
	if err = os.Mkdir(filepath.Join(dir, "media"), 0700); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "CREATE ROLE "+s.ID+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '"+hex.EncodeToString(n.secret(s.ID, "postgres"))+"'"); err != nil {
		return Store{}, "", errors.New("creazione ruolo fallita")
	}
	role = true
	if _, err = conn.Exec(ctx, "GRANT "+s.ID+" TO CURRENT_USER"); err != nil {
		return Store{}, "", err
	}
	if _, err = conn.Exec(ctx, "CREATE DATABASE "+s.ID+" OWNER "+s.ID+" TEMPLATE template0 ENCODING 'UTF8'"); err != nil {
		return Store{}, "", err
	}
	created = true
	if _, err = conn.Exec(ctx, "REVOKE ALL ON DATABASE "+s.ID+" FROM PUBLIC"); err != nil {
		return Store{}, "", err
	}
	site, err = n.initialize(ctx, &s, true)
	if err != nil {
		return Store{}, "", err
	}
	code, err := site.Issue(ctx)
	if err != nil {
		return Store{}, "", err
	}
	if assistance != nil {
		password := n.initialPassword(s.ID)
		s.AssistedOwnerID, err = site.Configure(ctx, code, s, *assistance, password)
		code = password
		if err != nil {
			return Store{}, "", err
		}
		s.Status = "assisted"
	}
	if err = n.register(ctx, conn, s); err != nil {
		return Store{}, "", err
	}
	published = true
	site.Start()
	n.mu.Lock()
	n.stores[domain] = s
	n.sites[domain] = site
	n.mu.Unlock()
	return s, code, nil
}
