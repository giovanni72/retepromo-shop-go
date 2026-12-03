package bootstrap

import (
	"net/url"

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
)

func options() laravel.Options {
	return laravel.Options{
		Register:   registerMailers,
		LogHandler: redactPasswordResetLogs,
		Routes: laravel.Routes{
			Web:      routes.Shop,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Views: resources.Views,
		Errors: web.Errors{
			DontFlash: []string{"token"},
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
	env := app.Env()
	if env.String("MAIL_MAILER", "log") != "smtp" {
		return nil
	}

	transport := mails.SMTP{
		Host:       env.String("MAIL_HOST", ""),
		Port:       env.String("MAIL_PORT", "587"),
		Encryption: env.String("MAIL_ENCRYPTION", "starttls"),
		Username:   env.String("MAIL_USERNAME", ""),
		Password:   env.String("MAIL_PASSWORD", ""),
	}
	if err := transport.Validate(); err != nil {
		return err
	}
	app.Mailer("smtp", transport)
	return nil
}

func inertiaMiddleware[U any](share func(*web.Request) (inertia.Props, error)) func(*laravel.Middleware, *config.Config) {
	return func(m *laravel.Middleware, cfg *config.Config) {
		if appURL, err := url.Parse(cfg.App.URL); err == nil && appURL.Hostname() != "" {
			m.Replace(middleware.TrustHosts{Hosts: []string{appURL.Hostname()}})
		}
		m.Web.Append(auth.Session[U]{}, inertia.Middleware{Share: share, ErrorPage: "Error"})
	}
}

func sharedProps(r *web.Request) inertia.Props {
	return inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}
}
