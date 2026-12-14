package bootstrap

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/support/tenancy"
)

func TestNoDefaultStoreForUnresolvedMode(t *testing.T) {
	for _, mode := range []string{"saas", "saass"} {
		for _, opts := range []laravel.Options{ShopOptions(), AdminOptions(), QueueWorkerOptions(), RouteListOptions()} {
			opts.Env = config.NewEnv(map[string]string{"SHOP_MODE": mode, "APP_ENV": "testing"})
			app, err := laravel.New(opts)
			if err == nil {
				app.Close()
				t.Fatalf("unexpected default store for %s", mode)
			}
			if !strings.Contains(err.Error(), "SHOP_MODE") {
				t.Fatalf("%s: %v", mode, err)
			}
		}
	}
}

func TestTenantBeforeSession(t *testing.T) {
	for _, opts := range []laravel.Options{ShopOptions(), AdminOptions()} {
		const path = "/admin/tenant-check"
		opts.Routes.Web = func(router *routing.Router, _ *config.Config) {
			router.Get(path, func(*web.Request) *web.Response { return web.Text("unexpected handler") })
		}
		opts.Env = config.NewEnv(map[string]string{"APP_ENV": "testing", "APP_URL": "https://negozio.test:8443", "SESSION_DRIVER": "memory", "CACHE_STORE": "memory", "APP_KEY": "12345678901234567890123456789012"})
		configure := opts.Middleware
		opts.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
			configure(m, cfg)
			m.Web.Prepend(web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
				tenant, ok := tenancy.Current(r)
				if !ok || tenant.ID != "single" || tenant.Origin != "https://negozio.test:8443" {
					t.Errorf("unexpected tenant %+v", tenant)
				}
				return web.NoContent()
			}))
		}
		app, err := laravel.New(opts)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { app.Close() })

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "https://negozio.test:8443"+path, nil)
		req.Header.Set("X-Tenant-ID", "other")
		app.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("%s: expected middleware on web route, got %d", path, rec.Code)
		}
	}
}
