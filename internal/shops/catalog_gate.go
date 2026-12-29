package shops

import (
	"context"
	"crypto/rand"
	"net/http"
	"strings"
	"sync"
	"time"

	"app/support/shoplocale"
)

type CatalogOperator struct {
	Name    string `json:"name"`
	CanEdit bool   `json:"canEdit"`
	Panel   string `json:"panel"`
}

type operatorKey struct{}

func WithCatalogOperator(ctx context.Context, operator CatalogOperator) context.Context {
	return context.WithValue(ctx, operatorKey{}, &operator)
}

func CurrentCatalogOperator(ctx context.Context) *CatalogOperator {
	op, _ := ctx.Value(operatorKey{}).(*CatalogOperator)
	return op
}

type CatalogGate struct {
	Cookie string
	Check  func(context.Context, string) *CatalogOperator
	mu     sync.Mutex
	grants map[string]catalogGrant
}

type catalogGrant struct {
	token   string
	expires time.Time
}

func (g *CatalogGate) issue(token string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.grants == nil {
		g.grants = make(map[string]catalogGrant)
	}
	now := time.Now()
	for id, v := range g.grants {
		if !now.Before(v.expires) {
			delete(g.grants, id)
		}
	}
	if len(g.grants) >= 1024 {
		return ""
	}
	id := rand.Text()
	g.grants[id] = catalogGrant{token, now.Add(30 * time.Second)}
	return id
}

func (g *CatalogGate) consume(id string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	v := g.grants[id]
	delete(g.grants, id)
	if time.Now().Before(v.expires) {
		return v.token
	}
	return ""
}

func (s *centralSites) openCatalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	if r.Method != "GET" {
		http.NotFound(w, r)
		return
	}
	c, err := r.Cookie(s.gate.Cookie)
	if err != nil {
		http.Redirect(w, r, "/admin/login", 302)
		return
	}
	if s.gate.Check(r.Context(), c.Value) == nil {
		http.Error(w, "Accesso al catalogo non autorizzato", 403)
		return
	}
	id := s.gate.issue(c.Value)
	if id == "" {
		http.Error(w, "Riprova tra poco", 503)
		return
	}
	http.Redirect(w, r, s.scheme+"catalogo."+s.base+"/access?grant="+id, 303)
}

func (s *centralSites) catalog(w http.ResponseWriter, r *http.Request, next http.Handler, t *traffic) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	if r.URL.Path == "/access" && r.Method == "GET" {
		token := s.gate.consume(r.URL.Query().Get("grant"))
		if token == "" || s.gate.Check(r.Context(), token) == nil {
			http.Error(w, "Accesso scaduto", 403)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.gate.Cookie, Value: token, Path: "/", HttpOnly: true, Secure: s.scheme == "https://", SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/products", 303)
		return
	}
	c, err := r.Cookie(s.gate.Cookie)
	var operator *CatalogOperator
	if err == nil {
		operator = s.gate.Check(r.Context(), c.Value)
	}
	if operator == nil {
		if r.Method == "GET" && (r.URL.Path == "/" || r.Header.Get("Sec-Fetch-Mode") == "navigate") {
			http.Redirect(w, r, s.scheme+"admin."+s.base+"/admin/open-catalog", 302)
		} else {
			http.Error(w, "Catalogo riservato", 403)
		}
		return
	}
	current := *operator
	current.Panel = s.scheme + "admin." + s.base + "/admin"
	r = r.WithContext(WithCatalogOperator(r.Context(), current))
	if r.URL.Path == "/ai-search" || r.URL.Path == ConversationPath {
		if s.search == nil || !(r.Method == "POST" || r.Method == "GET" && r.URL.Path == "/ai-search") {
			http.NotFound(w, r)
			return
		}
		s.search(&privateCatalogResponse{w}, r, t, next)
		return
	}
	_, p := shoplocale.Split(r.URL.Path)
	recommendations := r.URL.Path == "/assistant/recommendations" && r.Method == "POST"
	section, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	switch section {
	case "assistant":
		if (!recommendations && p != "/assistant/products" && !strings.HasPrefix(p, "/assistant/products/")) || s.assistantReady == nil || !s.assistantReady(r.Context()) {
			http.NotFound(w, r)
			return
		}
	case "", "products", "catalog", "search", "search-suggestions", "brands", "pages", "promotions", "build", "catalog-media", "module-assets", "storage", "images", "favicon.ico":
	default:
		http.NotFound(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" && !(r.Method == "POST" && section == "products") && !recommendations {
		http.NotFound(w, r)
		return
	}
	t.serve(&privateCatalogResponse{w}, r, next)
}

type privateCatalogResponse struct{ http.ResponseWriter }

func (w *privateCatalogResponse) WriteHeader(code int) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.ResponseWriter.WriteHeader(code)
}
func (w *privateCatalogResponse) Write(p []byte) (int, error) {
	w.Header().Set("Cache-Control", "private, no-store")
	return w.ResponseWriter.Write(p)
}
