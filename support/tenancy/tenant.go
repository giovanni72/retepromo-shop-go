// Package tenancy binds a request to the store selected by the application.
package tenancy

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

const ModeEnv = "SHOP_MODE"

// Store the identity only. Connections, transactions, storage and module
// clients must stay on the active Laravel scope, including when mounting admin.
type TenantContext struct {
	ID     string
	Origin string
}

type tenantKey struct{}

func Current(ctx context.Context) (TenantContext, bool) {
	t, ok := ctx.Value(tenantKey{}).(TenantContext)
	return t, ok
}

func Origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

// Until the platform registry supplies isolated applications, the ordinary
// bootstrap must never run a SaaS request or worker on the default database.
func CheckStandalone(env *config.Env) error {
	switch env.String(ModeEnv, "single") {
	case "single":
		return nil
	case "saas":
		return errors.New("SHOP_MODE=saas richiede il registro dei negozi, non ancora disponibile")
	default:
		return errors.New("SHOP_MODE deve essere single o saas")
	}
}

func Single(cfg *config.Config) TenantContext {
	return TenantContext{ID: "single", Origin: Origin(cfg.App.URL)}
}

func (t TenantContext) Handle(r *web.Request, next web.Next) *web.Response {
	if inherited, ok := Current(r); ok && inherited != t {
		return web.Text("Misdirected Request").WithStatus(http.StatusMisdirectedRequest).WithHeader("Cache-Control", "no-store")
	}
	if t.ID != "single" {
		u, err := url.Parse(t.Origin)
		if t.ID == "" || err != nil || t.Origin == "" || Origin(t.Origin) != t.Origin || !strings.EqualFold(u.Hostname(), r.Hostname()) {
			return web.Text("Not Found").WithStatus(http.StatusNotFound).WithHeader("Cache-Control", "no-store")
		}
	}
	return next(r.WithContext(context.WithValue(r.Context(), tenantKey{}, t)))
}
