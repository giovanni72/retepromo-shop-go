package shops

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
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
