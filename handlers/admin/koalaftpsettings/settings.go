package koalaftpsettings

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/koalasource"
)

func Update(r *web.Request) *web.Response {
	var input struct {
		koalasource.FTPSettings
		Password string `json:"password"`
	}
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	input.FTPSettings.Normalize()
	if field := input.FTPSettings.Check(); field != "" {
		return web.Invalid(field, "Controlla questo campo della sorgente immagini Koala.")
	}
	if len(input.Password) > 1024 || strings.ContainsFunc(input.Password, unicode.IsControl) {
		return web.Invalid("password", "La password della sorgente immagini non è valida.")
	}
	store := services.From(r).Koala
	err := db.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, models.CurrentUser(r), adminaccess.IntegrationsWrite); err != nil {
			return err
		}
		return store.SaveFTP(ctx, input.FTPSettings, input.Password)
	})
	switch {
	case errors.Is(err, koalasource.ErrKey):
		return web.Invalid("password", "Controlla la chiave privata del negozio.")
	case errors.Is(err, koalasource.ErrRevision):
		return web.Invalid("revision", "La configurazione FTPS è cambiata. Ricarica la pagina.")
	case errors.Is(err, koalasource.ErrPassword):
		return web.Invalid("password", "Inserisci la password della sorgente immagini Koala.")
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Sorgente immagini Koala salvata.")
	return web.RedirectRoute("settings.koala")
}
