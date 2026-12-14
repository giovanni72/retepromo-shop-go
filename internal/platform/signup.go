package platform

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"

	"app/internal/deploymentdb"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
)

//go:embed signup.html
var signupHTML string
var signupTemplate = template.Must(template.New("signup").Parse(signupHTML))

type signup struct {
	host   string
	pool   *sql.DB
	plans  map[string]string
	mu     sync.Mutex
	minute int64
	count  int
}
type message struct{ Kind, Body, Reply, Link string }
type member struct {
	Domain, Plan, Until, Status string
	Configurator, Desired       bool
	Messages                    []message
	Plans                       map[string]string
	Registered                  bool
}

func serveSignup(ctx context.Context, env *config.Env) error {
	host, err := domain(env.String("PLATFORM_SIGNUP_HOST", ""))
	if err != nil {
		return err
	}
	plans, err := priceMap(env)
	if err != nil {
		return err
	}
	addr, err := deploymentdb.Address(env.String("PLATFORM_SIGNUP_URL", ""), "signup")
	for _, key := range []string{"PLATFORM_KEY", "PLATFORM_STRIPE_KEY", "PLATFORM_PROVISION_URL", "PLATFORM_DATABASE_URL", "CATALOG_EDITOR_URL", "CATALOG_WRITER_URL", "CATALOG_READER_URL", "DATABASE_URL", "PLATFORM_MODULE_ROOT", "PLATFORM_OPERATOR_SOCKET"} {
		if env.String(key, "") != "" {
			return errors.New("configurazione registrazione non isolata")
		}
	}
	if err != nil || !platformPath.MatchString(addr.Path) {
		return errors.New("configurazione registrazione non isolata")
	}
	conn, err := db.Open(db.Config{URL: addr.String(), MaxConnections: 4}, postgres.Driver)
	if err != nil {
		return err
	}
	defer conn.Close()
	handler := &signup{host: host, pool: conn.Pool(), plans: plans}
	if err = handler.checkRole(ctx); err != nil {
		return err
	}
	cert, err := tls.LoadX509KeyPair(env.String("PLATFORM_SIGNUP_CERT", ""), env.String("PLATFORM_SIGNUP_KEY", ""))
	if err != nil {
		return err
	}
	listener, err := tls.Listen("tcp", env.String("PLATFORM_SIGNUP_LISTEN", "127.0.0.1:9443"), &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13})
	if err != nil {
		return err
	}
	return runListener(ctx, listener, handler)
}
func (s *signup) checkRole(ctx context.Context) error {
	var ok bool
	err := s.pool.QueryRowContext(ctx, `SELECT NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
 AND NOT has_table_privilege('platform_stores','SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('platform_stores','SELECT,INSERT,UPDATE')
 AND NOT has_any_column_privilege('platform_accounts','SELECT,INSERT,UPDATE')
 AND NOT has_any_column_privilege('platform_requests','SELECT,UPDATE')
 AND NOT has_any_column_privilege('platform_messages','UPDATE')
 AND NOT has_table_privilege('platform_accounts','SELECT,INSERT,UPDATE,DELETE,TRUNCATE')
 AND NOT has_table_privilege('platform_messages','UPDATE,DELETE,TRUNCATE')
 AND NOT has_column_privilege('platform_messages','reply','INSERT')
 AND has_table_privilege('platform_members','SELECT') FROM pg_roles WHERE rolname=current_user`).Scan(&ok)
	if err != nil || !ok {
		return errors.New("permessi registrazione non validi")
	}
	return nil
}
func (s *signup) allow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := time.Now().Unix() / 60
	if m != s.minute {
		s.minute = m
		s.count = 0
	}
	s.count++
	return s.count <= 120
}
func (s *signup) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.TLS == nil || r.Host != s.host || r.TLS.ServerName != s.host || r.URL.Path != "/" || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	var v member
	if r.Method != "GET" {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if r.Method != "POST" || r.Header.Get("Origin") != "https://"+s.host || r.ParseForm() != nil {
			http.Error(w, "Richiesta non valida", 403)
			return
		}
		if !s.allow() {
			http.Error(w, "Riprova tra un minuto", 429)
			return
		}
		if err := s.submit(r, &v); err != nil {
			http.Error(w, "Verifica i dati e le richieste già aperte.", 400)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = signupTemplate.Execute(w, v)
}
func (s *signup) submit(r *http.Request, v *member) error {
	ctx := r.Context()
	field := r.PostForm.Get
	kind := field("action")
	var random [16]byte
	rand.Read(random[:])
	id := fmt.Sprintf("%x", random)
	invalid := errors.New("richiesta non valida")
	if kind == "signup" {
		host, err := domain(field("domain"))
		email := field("email")
		addr, e := mail.ParseAddress(email)
		if err != nil || host == s.host || e != nil || addr.Address != email || len(email) > 254 {
			return invalid
		}
		_, err = s.pool.ExecContext(ctx, "INSERT INTO platform_requests(id,domain,email) VALUES($1,$2,$3)", id, host, email)
		v.Registered = err == nil
		return err
	}
	var account string
	err := s.pool.QueryRowContext(ctx, `SELECT request_id,domain,plan,status,to_char(access_until AT TIME ZONE 'UTC','YYYY-MM-DD HH24:MI'),configurator,desired_module FROM platform_members WHERE digest=$1`, tokenDigest(field("token"))).Scan(&account, &v.Domain, &v.Plan, &v.Status, &v.Until, &v.Configurator, &v.Desired)
	if err != nil {
		return invalid
	}
	v.Plans = s.plans
	body := strings.TrimSpace(field("body"))
	switch kind {
	case "support":
		if body == "" || len(body) > 3000 {
			return invalid
		}
	case "checkout":
		body = field("plan")
		if s.plans[body] == "" {
			return invalid
		}
	case "portal":
		body = ""
	case "view":
	default:
		return invalid
	}
	if kind != "view" {
		if _, err = s.pool.ExecContext(ctx, "INSERT INTO platform_messages(id,request_id,kind,body) VALUES($1,$2,$3,$4)", id, account, kind, body); err != nil {
			return err
		}
	}
	rows, err := s.pool.QueryContext(ctx, `SELECT kind,body,coalesce(reply,'') FROM platform_messages WHERE request_id=$1 ORDER BY created_at DESC LIMIT 20`, account)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.Kind, &m.Body, &m.Reply); err != nil {
			return err
		}
		if m.Kind != "support" && stripeLink(m.Reply) {
			m.Link = m.Reply
			m.Reply = ""
		}
		v.Messages = append(v.Messages, m)
	}
	return rows.Err()
}
