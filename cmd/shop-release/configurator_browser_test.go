package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"
)

// Only expose the isolated webtest clients to the Chromium test on loopback.
func browserConfigurator(t *testing.T, shop, admin *laraveltest.Client, id int64, product string, label ...string) {
	t.Helper()
	if os.Getenv("CONFIGURATOR_BROWSER") != "1" {
		return
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/build/assets/") {
			http.StripPrefix("/build/assets/", http.FileServer(http.Dir(filepath.Join(root, "public/build/assets")))).ServeHTTP(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		c := shop
		if strings.HasPrefix(r.URL.Path, "/admin/") {
			c = admin
		}
		r.Header.Del("Cookie")
		r.Header.Del("Accept-Encoding")
		res := c.WithoutRedirects().Do(r)
		for key, values := range res.Header {
			if key != "Set-Cookie" {
				w.Header()[key] = values
			}
		}
		w.WriteHeader(res.Status)
		_, _ = w.Write([]byte(res.Body))
	}))
	defer server.Close()
	args := append([]string{"tests/configurator-views.mjs", server.URL, fmt.Sprint(id), product}, label...)
	cmd := exec.CommandContext(t.Context(), "node", args...)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}
