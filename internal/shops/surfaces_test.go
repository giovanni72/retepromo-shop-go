package shops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCentralSurfaces(t *testing.T) {
	base, _ := url.Parse("http://localhost:8000")
	n := &Network{central: base}
	if err := n.SplitCentral(nil); err != nil {
		t.Fatal(err)
	}
	h := n.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, c := range []struct {
		path   string
		status int
	}{
		{"localhost:8000/", 200}, {"localhost:8000/admin", 302}, {"retepromo.localhost:8000/products", 404}, {"admin.retepromo.localhost:8000/admin", 204}, {"admin.retepromo.localhost:8000/admin/../products", 404}, {"admin.retepromo.localhost:8000/products", 404}, {"localhost:8000/health/ready", 204}, {"catalogo.retepromo.localhost:8000/products", 403}, {"admin.retepromo.localhost:8001/admin", 421}, {"unknown.localhost:8000/", 421},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+c.path, nil))
		if w.Code != c.status {
			t.Errorf("%s: %d", c.path, w.Code)
		}
	}
	if !n.reserved("catalogo.retepromo.localhost") || n.reserved("negozio1.localhost") {
		t.Fatal("domini riservati")
	}
}

func TestCatalogAccess(t *testing.T) {
	base, _ := url.Parse("https://retepromo.com")
	n := &Network{central: base}
	live := true
	gate := &CatalogGate{Cookie: "preview", Check: func(_ context.Context, v string) *CatalogOperator {
		if live && v == "valid" {
			return &CatalogOperator{Name: "Test"}
		}
		return nil
	}}
	if err := n.SplitCentral(gate); err != nil {
		t.Fatal(err)
	}
	h := n.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op := CurrentCatalogOperator(r.Context())
		if op == nil || op.Panel != "https://admin.retepromo.com/admin" || op.CanEdit || op.Name != "Test" {
			t.Fatal("invalid operator")
		}
		w.Header().Set("Cache-Control", "public")
		w.WriteHeader(204)
	}))
	get := func(u string, c *http.Cookie, status int) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", u, nil)
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d", u, w.Code)
		}
		return w
	}
	admin := "https://admin.retepromo.com/admin/open-catalog"
	catalog := "https://catalogo.retepromo.com"
	get(admin, &http.Cookie{Name: "preview", Value: "invalid"}, 403)
	link := get(admin, &http.Cookie{Name: "preview", Value: "valid"}, 303).Header().Get("Location")
	c := get(link, nil, 303).Result().Cookies()[0]
	if c.Domain != "" || !c.Secure || !c.HttpOnly {
		t.Fatal("cookie scope")
	}
	get(link, nil, 403)
	for _, p := range []string{"/products", "/catalog-media/a/b", "/en/products/x/price"} {
		get(catalog+p, nil, 403)
		if get(catalog+p, c, 204).Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("cache")
		}
	}
	for _, p := range []string{"/admin", "/checkout", "/it/register", "/sitemap.xml", "/api/orders"} {
		get(catalog+p, c, 404)
	}
	live = false
	get(catalog+"/products", c, 403)
}

func TestCommercialLanding(t *testing.T) {
	base, _ := url.Parse("https://retepromo.com")
	n := &Network{central: base}
	if err := n.SplitCentral(nil); err != nil {
		t.Fatal(err)
	}
	h := n.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unexpected shop request") }))
	for _, c := range []struct {
		method, path string
		status       int
		content      string
	}{
		{"GET", "/", 200, "text/html"}, {"HEAD", "/", 200, "text/html"}, {"POST", "/", 404, ""},
		{"GET", "/retepromo/favicon", 200, "image/svg+xml"}, {"GET", "/retepromo/logo-dark", 404, ""},
		{"GET", "/retepromo/logo", 200, "image/svg+xml"}, {"HEAD", "/retepromo/logo", 200, "image/svg+xml"},
		{"GET", "/retepromo/site.js", 200, "javascript"}, {"GET", "/retepromo/site.css", 200, "text/css"}, {"GET", "/retepromo/gadget.webp", 200, "image/webp"},
		{"GET", "/retepromo/index.html", 404, ""}, {"GET", "/retepromo/../products", 404, ""}, {"GET", "/products", 404, ""}, {"GET", "/catalog-media/1/original", 404, ""},
	} {
		r := httptest.NewRequest(c.method, "https://retepromo.com"+c.path, nil)
		r.Header.Set("X-Forwarded-Host", "other.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.status || !strings.Contains(w.Header().Get("Content-Type"), c.content) || w.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s %s: %d %v", c.method, c.path, w.Code, w.Header())
		}
		if c.method == "HEAD" && w.Body.Len() != 0 {
			t.Error("HEAD body")
		}
		if c.path == "/" && c.method == "GET" {
			for _, part := range []string{`rel="canonical" href="https://retepromo.com/"`, `rel="icon" href="/retepromo/favicon"`, `src="/retepromo/logo"`, `id="preventivo"`, `id="faq"`, `href="mailto:`} {
				if !strings.Contains(w.Body.String(), part) {
					t.Errorf("missing %s", part)
				}
			}
		}
	}
}

func TestCentralBrandingSurfaces(t *testing.T) {
	base, _ := url.Parse("https://retepromo.com")
	n := &Network{central: base}
	if err := n.SplitCentral(nil); err != nil {
		t.Fatal(err)
	}
	image := func(value string) brandImage { return brandImage{[]byte(value), "image/png"} }
	n.surfaces.branding.Store(&centralBranding{image("light"), image("icon")})
	h := n.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unexpected shop request") }))
	public := httptest.NewRecorder()
	h.ServeHTTP(public, httptest.NewRequest("GET", "https://retepromo.com/retepromo/logo", nil))
	logo, err := landingFiles.ReadFile("landing/logo.svg")
	if err != nil || public.Code != 200 || public.Body.String() != string(logo) {
		t.Fatalf("landing logo must be independent of central uploads: %d %v", public.Code, err)
	}
	for path, want := range map[string]string{
		"admin.retepromo.com/retepromo/logo":    "light",
		"retepromo.com/retepromo/favicon":       "icon",
		"admin.retepromo.com/retepromo/favicon": "icon",
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "https://"+path, nil))
		if w.Code != 200 || w.Body.String() != want || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s: %d %v %s", path, w.Code, w.Header(), w.Body.String())
		}
	}
}

func TestLocalLandingBrandingAndPreview(t *testing.T) {
	base, _ := url.Parse("http://localhost:8000")
	n := &Network{central: base}
	if err := n.SplitCentral(nil); err != nil {
		t.Fatal(err)
	}
	n.surfaces.branding.Store(&centralBranding{logo: brandImage{data: []byte("SaaS"), mime: "image/png"}})
	h := n.Handler(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("unexpected shop request") }))
	for _, origin := range []string{"http://localhost:8000/", "http://retepromo.localhost:8000/"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", origin, nil))
		for _, part := range []string{`src="/retepromo/logo"`, `href="/retepromo/favicon"`, `href="/retepromo/site.css`, `src="/retepromo/site.js`, `src="/retepromo/gadget.webp"`} {
			if !strings.Contains(w.Body.String(), part) {
				t.Errorf("%s missing local asset %s", origin, part)
			}
		}
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", origin+"retepromo/logo", nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/svg+xml" || strings.Contains(w.Body.String(), "SaaS") {
			t.Errorf("wrong public logo for %s", origin)
		}
	}
	preview, err := n.PreviewLanding(LandingDefaults())
	if err != nil || !strings.Contains(preview, `src="http://retepromo.localhost:8000/retepromo/logo"`) {
		t.Fatalf("preview must use the public logo: %v", err)
	}
}
