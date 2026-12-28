package feature_test

import (
	"os"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/tests"
)

type slowStorageProbe struct{}

func (slowStorageProbe) Install(_ testing.TB, options *laravel.Options) {
	register := options.Routes.Web
	options.Routes.Web = func(router *routing.Router, cfg *config.Config) {
		slow := web.MiddlewareFunc(func(r *web.Request, _ web.Next) *web.Response {
			select {
			case <-r.Done():
				return web.Abort(503)
			case <-time.After(31 * time.Second):
				return web.JSON(map[string]bool{"completed": true})
			}
		})
		register(router.Middleware(slow), cfg)
	}
}

// Exercise the deployed route budget without sending credentials or contacting Hetzner.
func TestSlowStorageConnection(t *testing.T) {
	if os.Getenv("RP_TEST_SLOW_STORAGE") != "1" {
		t.Skip("requires a real wait longer than the default 30s timeout")
	}
	c := tests.NewAdmin(t, slowStorageProbe{})
	c.PostJSON("/admin/shops/storage-connections", map[string]any{}).AssertOK().AssertJSONPath("completed", true)
}
