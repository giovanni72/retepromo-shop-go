package koalasettings

import (
	"context"
	"errors"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/koalasource"
)

func Edit(r *web.Request) *web.Response {
	settings, err := services.From(r).Koala.View(r)
	if err != nil {
		return web.Fail(err)
	}
	ftp, err := services.From(r).Koala.ViewFTP(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Settings/Koala", inertia.Props{"settings": settings, "ftp": ftp}).WithHeader("Cache-Control", "no-store")
}

func Update(r *web.Request) *web.Response {
	var input struct {
		koalasource.Settings
		Password string `json:"password"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	input.Settings.Normalize()
	if field := input.Settings.Check(); field != "" {
		return web.Invalid(field, "Controlla questo campo della sorgente Koala.")
	}
	if len(input.Password) > 1024 || strings.ContainsAny(input.Password, "\x00\r\n") {
		return web.Invalid("password", "La password della sorgente non è valida.")
	}
	store := services.From(r).Koala
	err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.IntegrationsWrite); err != nil {
			return err
		}
		return store.Save(ctx, input.Settings, input.Password)
	})
	switch {
	case errors.Is(err, koalasource.ErrKey):
		return web.Invalid("password", "Controlla la chiave privata del negozio o inserisci la password della sorgente.")
	case errors.Is(err, koalasource.ErrRevision):
		return web.Invalid("revision", "La configurazione Koala è cambiata. Ricarica la pagina.")
	case errors.Is(err, koalasource.ErrPassword):
		return web.Invalid("password", "Inserisci la password della sorgente Koala.")
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sorgente Koala salvata.")
	return web.RedirectRoute("settings.koala")
}
