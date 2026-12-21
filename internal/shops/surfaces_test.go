package shops

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestCentralSurfaces(t *testing.T) {
	base, _ := url.Parse("http://localhost:8000")
	n := &Network{central: base}
	if err := n.SplitCentral(); err != nil {
		t.Fatal(err)
	}
	h := n.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	for _, c := range []struct {
		path   string
		status int
	}{
		{"localhost:8000/", 200}, {"localhost:8000/admin", 302}, {"redpromo.localhost:8000/products", 404}, {"admin.redpromo.localhost:8000/admin", 204}, {"admin.redpromo.localhost:8000/admin/../products", 404}, {"admin.redpromo.localhost:8000/products", 404}, {"localhost:8000/health/ready", 204}, {"catalogo.redpromo.localhost:8000/products", 403}, {"admin.redpromo.localhost:8001/admin", 421}, {"unknown.localhost:8000/", 421},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+c.path, nil))
		if w.Code != c.status {
			t.Errorf("%s: %d", c.path, w.Code)
		}
	}
	if !n.reserved("catalogo.redpromo.localhost") || n.reserved("negozio1.localhost") {
		t.Fatal("domini riservati")
	}
}
