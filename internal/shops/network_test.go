package shops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestDomain(t *testing.T) {
	for _, raw := range []string{"", "localhost", "*.esempio.it", "https://negozio.it", "a.it/p", "a.it:8000", "a.it.", "-esempio.it", "esempio-.it", "a..it", "127.0.0.1", "www.123", "a@b.it", strings.Repeat("x", 64) + ".it"} {
		if _, err := Domain(raw); err == nil {
			t.Errorf("dominio accettato: %q", raw)
		}
	}
	if got, err := Domain("  Uno.Esempio.IT "); err != nil || got != "uno.esempio.it" {
		t.Fatal(got, err)
	}
}

func TestRoutingAndSeparation(t *testing.T) {
	central, _ := url.Parse("http://central.test:8000")
	provision, _ := url.Parse("postgres://manager:private@localhost/central")
	n := Network{central: central, provision: provision, key: "test", root: t.TempDir(), moduleRoot: "/modules", stores: map[string]Store{"a.test": {}, "b.test": {}}, sites: map[string]*Instance{"a.test": {Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(201) })}}}
	handler := n.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	for host, status := range map[string]int{"central.test:8000": 200, "A.test:8000": 201, "a.test": 421, "a.test:8080": 421, "unknown.test:8000": 421, "b.test:8000": 503} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://"+host+"/", nil)
		r.Header.Set("X-Forwarded-Host", "central.test:8000")
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Errorf("%s: %d", host, w.Code)
		}
	}
	if _, _, err := n.Create(context.Background(), Store{Domain: "CENTRAL.test"}, nil); err != ErrDomain {
		t.Fatal(err)
	}
	a := n.environment(Store{ID: "first"})
	b := n.environment(Store{ID: "second", Modules: []string{"koala-import"}})
	for _, key := range []string{"APP_KEY", "DATABASE_URL", "CATALOG_MEDIA_ROOT", "SHOP_MODULE_ROOT"} {
		if a.String(key, "") == b.String(key, "") {
			t.Error(key)
		}
	}
	if strings.Contains(a.String("DATABASE_URL"), "manager") || a.String("SHOP_MODULE_ROOT") != "" || a.String("SHOPS_PROVISION_URL") != "" {
		t.Fatal("configurazione centrale ereditata")
	}
}

func TestStorefrontAccess(t *testing.T) {
	for _, test := range []struct {
		method, path string
		allowed      bool
	}{
		{"GET", "/admin", true}, {"GET", "/build/assets/app.js", true}, {"GET", "/admin/login", true},
		{"POST", "/api/payments/stripe/webhook", true}, {"GET", "/", false}, {"POST", "/checkout", false},
		{"GET", "/admin/../checkout", false}, {"GET", "/administrator", false}, {"POST", "/build/file", false},
	} {
		if serviceRequest(httptest.NewRequest(test.method, test.path, nil)) != test.allowed {
			t.Fatal(test)
		}
	}
}
