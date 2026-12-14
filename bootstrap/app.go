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
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/mails"
	"app/resources"
	"app/routes"
	"app/services"
	"app/support/adminaccess"
	"app/support/fiscal"
	"app/support/regional"
	"app/support/shoplocale"
	"app/support/tenancy"
)

func options() laravel.Options {
	return laravel.Options{
		Register:   registerStore,
		LogHandler: redactAccountLinkLogs,
		Routes: laravel.Routes{
			Web:      routes.Shop,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Views: resources.Views,
		Errors: web.Errors{
			DontFlash: []string{"token"},
			Render:    renderExpiredPage,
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

func registerStore(app *laravel.Registrar) error {
	if err := tenancy.CheckStandalone(app.Env()); err != nil {
		return err
	}
	store := mails.NewSMTPStore(app.Env())
	app.Mailer("smtp", store.Transport("smtp"))
	app.Mailer("log", store.Transport("log"))
	return nil
}

func inertiaMiddleware[U auth.Authenticatable](id string, share func(*web.Request) (inertia.Props, error), afterAuth ...web.Middleware) func(*laravel.Middleware, *config.Config) {
	return func(m *laravel.Middleware, cfg *config.Config) {
		if appURL, err := url.Parse(cfg.App.URL); err == nil && appURL.Hostname() != "" {
			m.Replace(middleware.TrustHosts{Hosts: []string{appURL.Hostname()}})
		}
		m.Global.Prepend(tenancy.TenantContext{ID: id, Origin: tenancy.Origin(cfg.App.URL)})
		m.Web.Append(auth.Session[U]{})
		m.Web.Append(afterAuth...)
		m.Web.Append(inertia.Middleware{Share: func(r *web.Request) (inertia.Props, error) {
			props, err := share(r)
			if err != nil {
				return nil, err
			}
			currency, err := fiscal.SettingsTable.WhereEq("id", 1).Value[string](r, "currency")
			if err != nil {
				return nil, err
			}
			props["storeCurrency"] = currency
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
	text := shoplocale.Text
	if r.URL.Path == "/admin" || strings.HasPrefix(r.URL.Path, "/admin/") {
		text = adminaccess.Text
	}
	return web.Back().WithStatus(http.StatusSeeOther).
		With("status", text(r, "La pagina è scaduta. Riprova.", "The page expired. Please try again."))
}
