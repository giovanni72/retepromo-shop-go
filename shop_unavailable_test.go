package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOfflineShopResponses(t *testing.T) {
	for _, tc := range []struct{ path, accept, content, body string }{
		{"/", "text/html", "text/html", "<h1>503</h1>"},
		{"/api/orders", "*/*", "application/json", `"status":503`},
		{"/admin/orders", "application/json", "application/json", `"status":503`},
	} {
		r := httptest.NewRequest("GET", tc.path, nil)
		r.Header.Set("Accept", tc.accept)
		w := httptest.NewRecorder()
		new(shopProcess).ServeHTTP(w, r)
		if w.Code != 503 || w.Header().Get("Retry-After") != "2" || !strings.HasPrefix(w.Header().Get("Content-Type"), tc.content) || !strings.Contains(w.Body.String(), tc.body) {
			t.Fatalf("%s: %v", tc.path, w)
		}
	}
}
