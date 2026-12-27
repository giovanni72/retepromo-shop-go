package bootstrap

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	translations "app/lang"
	"app/listeners"
	"app/mails"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/adminaccess"
	"app/support/fiscal"
	"app/support/regional"
)

func options() laravel.Options {
	return laravel.Options{
		Register:   registerMailers,
		LogHandler: redactAccountLinkLogs,
		Routes: laravel.Routes{
			Web:      routes.Shop,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Views:        resources.Views,
		Translations: translations.Files,
		Errors: web.Errors{
			DontFlash: []string{"token"},
			Render:    renderExpiredPage,
			Respond:   jsonError,
		},

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,

		Services: laravel.BuildServices(services.New),
	}
}

func registerMailers(app *laravel.Registrar) error {
	store := mails.NewSMTPStore(app.Env())
	app.Mailer("smtp", store.Transport("smtp"))
	app.Mailer("log", store.Transport("log"))
	return nil
}

// Only the coordinator serves the authenticated catalogue and the separate panel.
// Tenant kernels keep the single host from their own APP_URL.
func TrustCentralHosts(shop, admin *laravel.Options) {
	for _, app := range []*laravel.Options{shop, admin} {
		configure := app.Middleware
		app.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
			configure(m, cfg)
			u, err := url.Parse(cfg.App.URL)
			if err != nil || u.Hostname() == "" {
				return
			}
			base := strings.ToLower(u.Hostname())
			if base == "localhost" {
				base = "retepromo.localhost"
			}
			hosts := []string{u.Hostname(), "admin." + base}
			if app == shop {
				hosts = append(hosts, "catalogo."+base)
			}
			m.Replace(middleware.TrustHosts{Hosts: hosts})
		}
	}
}

func inertiaMiddleware[U auth.Authenticatable](share func(*web.Request) (inertia.Props, error), afterAuth ...web.Middleware) func(*laravel.Middleware, *config.Config) {
	return func(m *laravel.Middleware, cfg *config.Config) {
		if appURL, err := url.Parse(cfg.App.URL); err == nil && appURL.Hostname() != "" {
			m.Replace(middleware.TrustHosts{Hosts: []string{appURL.Hostname()}})
		}
		m.Web.Append(auth.Session[U]{})
		m.Web.Append(afterAuth...)
		m.Web.Append(inertia.Middleware{Share: func(r *web.Request) (inertia.Props, error) {
			props, err := share(r)
			if err != nil {
				return nil, err
			}
			pricing, err := fiscal.Load(r)
			if err != nil {
				return nil, err
			}
			props["storeCurrency"] = pricing.Currency
			props["priceDisplay"] = pricing.PriceDisplay
			props["storeRegional"] = inertia.Lazy(func(ctx context.Context) (map[string]string, error) {
				settings, err := regional.Load(ctx)
				if err != nil {
					return nil, err
				}
				return map[string]string{"time_zone": settings.TimeZone, "date_format": settings.DateFormat}, nil
			})
			return props, nil
		}, ErrorPage: "Error"})
	}
}

func sharedProps(r *web.Request) inertia.Props {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}
}

// CSRF runs before inertia.Middleware: a 303 keeps PUT and DELETE forms from repeating their method on the way back.
func renderExpiredPage(r *web.Request, err error) *web.Response {
	if !errors.Is(err, middleware.ErrCSRFTokenMismatch) || r.Header.Get("X-Inertia") == "" {
		return nil
	}
	ctx := r.Context()
	if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
		ctx = adminaccess.GuestLocaleContext(r)
	}
	return web.Back().WithStatus(http.StatusSeeOther).
		With("status", lang.Get(ctx, "The page expired. Please try again."))
}

func jsonError(r *web.Request, res *web.Response, err error) *web.Response {
	if res.Status < 400 || !r.ExpectsJSON() || r.Header.Get("X-Inertia") != "" {
		return res
	}
	message := web.PublicMessage(r, err)
	if res.Status >= 500 {
		// Keep internal errors out of AJAX responses even when debug mode is on.
		if explicit, ok := errors.AsType[*web.Error](err); !ok || explicit.Err != nil {
			message = "Server Error"
		}
	}
	body := map[string]any{"status": res.Status, "message": message, "request_id": r.ID()}
	if invalid, ok := errors.AsType[*web.InputError](err); ok && (res.Status == http.StatusUnprocessableEntity || res.Status == http.StatusTooManyRequests) {
		body["errors"] = invalid.Fields
	}
	return res.WithBody(web.JSON(body)).WithHeader("Cache-Control", "no-store")
}
