package platform

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.laravel.com/config"
)

//go:embed panel.html
var panelHTML string

var panelTemplate = template.Must(template.New("panel").Funcs(template.FuncMap{"requestID": func() string { var id [16]byte; rand.Read(id[:]); return fmt.Sprintf("%x", id) }}).Parse(panelHTML))

type panel struct {
	host string
	call func(context.Context, action) (report, error)
}

func (p panel) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	p.serve(w, req, nil)
}
func (p panel) serve(w http.ResponseWriter, req *http.Request, ui *consoleAssets) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if req.Host != p.host || req.TLS == nil || req.TLS.ServerName != p.host || len(req.TLS.VerifiedChains) == 0 || len(req.TLS.PeerCertificates) == 0 {
		http.NotFound(w, req)
		return
	}
	a := action{Actor: fmt.Sprintf("%x", sha256.Sum256(req.TLS.PeerCertificates[0].Raw))}
	if ui != nil {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self' data:; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		switch req.URL.Path {
		case "/panel.js", "/panel.css":
			if req.Method != "GET" {
				http.NotFound(w, req)
				return
			}
			if req.URL.Path == "/panel.js" {
				w.Header().Set("Content-Type", "text/javascript")
				_, _ = w.Write(ui.js)
			} else {
				w.Header().Set("Content-Type", "text/css")
				_, _ = w.Write(ui.css)
			}
			return
		case "/catalog", "/catalog/image":
			p.catalogHTTP(w, req, a, ui)
			return
		}
	}
	if req.URL.Path != "/" || req.URL.RawQuery != "" {
		http.NotFound(w, req)
		return
	}
	switch req.Method {
	case http.MethodGet:
	case http.MethodPost:
		req.Body = http.MaxBytesReader(w, req.Body, 4096)
		if req.Header.Get("Origin") != "https://"+p.host || req.ParseForm() != nil || req.PostForm.Get("confirm") != "yes" {
			http.Error(w, "Conferma richiesta", 403)
			return
		}
		f := req.PostForm.Get
		a.ID, a.Operation, a.Domain, a.Plan, a.Until = f("request"), f("operation"), f("domain"), f("plan"), f("until")
		a.Configurator = f("configurator") == "yes"
		if a.Operation == "plan" {
			version, err := strconv.ParseInt(f("plan_revision"), 10, 64)
			if err != nil || version < 0 {
				http.Error(w, "Piano non valido", 422)
				return
			}
			a.PlanRevision = version
		}
		a.Revision, _ = strconv.ParseInt(f("revision"), 10, 64)
		if a.Operation == "" || !actionID.MatchString(a.ID) {
			http.Error(w, "Richiesta non valida", 422)
			return
		}
	default:
		w.WriteHeader(405)
		return
	}
	result, err := p.call(req.Context(), a)
	if err != nil {
		http.Error(w, "Verifica lo stato del negozio prima di riprovare.", 503)
		return
	}
	if ui != nil && result.Code == "" {
		if req.Method == "POST" {
			req.Header.Del("X-Inertia")
		}
		ui.render(w, req, result)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if result.Failed {
		w.WriteHeader(http.StatusConflict)
	}
	_ = panelTemplate.Execute(w, result)
}

func panelConfig(env *config.Env) (string, string, error) {
	host, err := domain(env.String("PLATFORM_PANEL_DOMAIN", ""))
	socket := env.String("PLATFORM_OPERATOR_SOCKET", "")
	if err != nil || !filepath.IsAbs(socket) || !privateDir(filepath.Dir(socket)) {
		return "", "", errors.New("dominio pannello o socket operatore non valido")
	}
	return host, socket, nil
}

func servePanel(ctx context.Context, env *config.Env) error {
	for _, key := range []string{"PLATFORM_PROVISION_URL", "PLATFORM_DATABASE_URL", "PLATFORM_KEY", "CATALOG_READER_URL", "CATALOG_EDITOR_URL", "CATALOG_WRITER_URL"} {
		if env.String(key, "") != "" {
			return errors.New("rimuovere i segreti operativi dal pannello")
		}
	}
	host, socket, err := panelConfig(env)
	if err != nil {
		return err
	}
	ca, err := os.ReadFile(env.String("PLATFORM_OPERATOR_CA", ""))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return errors.New("CA operatori non valida")
	}
	cert, err := tls.LoadX509KeyPair(env.String("PLATFORM_TLS_CERT", ""), env.String("PLATFORM_TLS_KEY", ""))
	if err != nil {
		return errors.New("certificato pannello non valido")
	}
	ui, err := loadConsole()
	if err != nil {
		return err
	}
	listener, err := tls.Listen("tcp", env.String("PLATFORM_PANEL_LISTEN", "127.0.0.1:8443"), &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS13})
	if err != nil {
		return err
	}
	p := socketPanel(host, socket)
	return runListener(ctx, listener, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.serve(w, r, ui) }))
}
func socketPanel(host, socket string) panel {
	return panel{host: host, call: func(ctx context.Context, a action) (report, error) {
		var dialer net.Dialer
		conn, err := dialer.DialContext(ctx, "unix", socket)
		if err != nil {
			return report{}, err
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(10 * time.Minute))
		if err = json.NewEncoder(conn).Encode(a); err != nil {
			return report{}, err
		}
		var result report
		err = json.NewDecoder(io.LimitReader(conn, 20<<20)).Decode(&result)
		return result, err
	}}
}
func runListener(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 11 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	return server.Serve(listener)
}

func (r *Registry) serveOperator(ctx context.Context, env *config.Env) error {
	host, socket, err := panelConfig(env)
	if err != nil {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(socket, 0600); err != nil {
		return err
	}
	op := operator{r, env.String("PLATFORM_PROVISION_URL", ""), env.String("SHOP_RECOVERY_BIN", ""), env.String("PLATFORM_BACKUP_ROOT", ""), host}
	stop := context.AfterFunc(ctx, func() { listener.Close() })
	defer stop()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		var a action
		if json.NewDecoder(io.LimitReader(conn, 9<<20)).Decode(&a) == nil {
			work, cancel := context.WithTimeout(ctx, 9*time.Minute)
			result, err := op.handle(work, a)
			cancel()
			if err == nil {
				conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
				_ = json.NewEncoder(conn).Encode(result)
			}
		}
		conn.Close()
	}
}
