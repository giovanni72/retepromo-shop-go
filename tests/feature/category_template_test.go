package feature_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/services"
	"app/tests"
)

func TestCentralCategoryTemplate(t *testing.T) {
	const path = "/admin/catalog/references/import/central-categories"
	const directory = "/admin/catalog/categories"
	shop := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant"}))
	central := tests.New(t)
	// Both test transactions share PostgreSQL. Isolate central writes from the shop tree lock.
	if _, err := db.Exec(central.Context(), "CREATE TEMP TABLE catalog_categories (LIKE public.catalog_categories INCLUDING ALL) ON COMMIT DROP"); err != nil {
		t.Fatal(err)
	}
	serve := func(handler http.Handler) *services.CentralCatalog {
		t.Helper()
		dir, err := os.MkdirTemp("/tmp", "cat")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		socket := dir + "/catalog.sock"
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		server := &http.Server{Handler: handler}
		go server.Serve(listener)
		t.Cleanup(func() { server.Close() })
		return services.RemoteCatalog(socket)
	}
	source := &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	parent := &services.Services{Managed: true, Central: &services.CentralCatalog{Upstream: serve(source.PublicFeed())}}
	handler := parent.CatalogHandler(func(ctx context.Context) context.Context { return ctx })
	denied := httptest.NewRecorder()
	handler.ServeHTTP(denied, httptest.NewRequest("POST", "/", strings.NewReader(`{"Action":"offers","Status":"pending","PerPage":10}`)))
	if denied.Code != http.StatusBadRequest {
		t.Fatal("product catalog must remain gated")
	}
	var calls atomic.Int32
	services.From(shop.Context()).Central = serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		handler.ServeHTTP(w, r)
	}))
	add := func(name string, parent any, active bool) int64 {
		t.Helper()
		id, err := db.Table("catalog_categories").InsertGetID(central.Context(), db.Values{"name": name, "slug": strings.ToLower(strings.ReplaceAll(name, " ", "-")), "parent_id": parent, "active": active})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add("Abbigliamento", nil, true)
	tech := add("Tecnologia", nil, true)
	add("Chiavette USB", tech, true)
	add("Hidden", add("Off", nil, false), true)
	shop.Post(path, url.Values{}).AssertRedirect("/admin/login")
	owner := shop.Create(factories.User.State(factories.Admin))
	admin := shop.ActingAs(&owner)
	page := admin.Get(directory).AssertProp("categoryTemplate.0.name", "Abbigliamento")
	page.ReloadOnly("rows", "filters", "querySuffix").AssertPropMissing("centralUnavailable").AssertPropMissing("categoryTemplate").AssertProp("rows.total", 0)
	if calls.Load() != 1 {
		t.Fatalf("category feed called %d times across full and partial visits", calls.Load())
	}
	admin.AssertDatabaseCount("catalog_categories", 0)
	admin.Post(path, url.Values{}).AssertRedirect(directory).AssertSessionHas("category_copy", map[string]any{"added": 3, "existing": 0, "skipped": 0})
	shop.NewBrowser().ActingAs(&owner).WithSession(map[string]any{"category_copy": map[string]any{"added": 3}}).Get(directory).AssertProp("copyResult.added", 3)
	admin.AssertDatabaseCount("catalog_categories", 3)
	id := catalogID(t, admin, "catalog_categories", "name", "Tecnologia")
	admin.AssertDatabaseHas("catalog_categories", db.Values{"parent_id": id, "name": "Chiavette USB"})
	add("Power bank", tech, true)
	admin.Post(path, url.Values{}).AssertRedirect(directory).AssertSessionHas("category_copy", map[string]any{"added": 1, "existing": 3, "skipped": 0})
	admin.AssertDatabaseHas("catalog_categories", db.Values{"parent_id": id, "name": "Power bank"})
	if _, err := db.Table("catalog_categories").WhereEq("id", id).Update(admin.Context(), db.Values{"name": "Digitale", "active": false}); err != nil {
		t.Fatal(err)
	}
	admin.Post(path, url.Values{}).AssertRedirect(directory).AssertSessionHas("category_copy", map[string]any{"added": 0, "existing": 1, "skipped": 3})
	admin.AssertDatabaseCount("catalog_categories", 4)
	admin.AssertDatabaseHas("catalog_categories", db.Values{"id": id, "name": "Digitale", "active": false})
}
