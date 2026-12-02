package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/jobs"
	"app/listeners"
	"app/mails"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Register: registerMailers,
		Routes: laravel.Routes{
			Web:      routes.Web,
			API:      routes.API,
			Channels: routes.Channels,
			Health:   "/up",
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})

			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Views: resources.Views,
		Users: []laravel.UserProvider{laravel.Users[models.User](models.AdminUsers{})},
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

func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{
		"name":   config.From(r).App.Name,
		"status": r.Session().Get("status"),
	}
	if user := models.CurrentUser(r); user != nil && user.IsAdmin {
		props["admin"] = map[string]string{"name": user.Name}
	}

	return props, nil
}
