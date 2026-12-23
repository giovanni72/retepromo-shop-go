package koalaftpsettings

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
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
		return web.Invalid(field, lang.Get(r, "Check this field in the Koala image source settings."))
	}
	if len(input.Password) > 1024 || strings.ContainsFunc(input.Password, unicode.IsControl) {
		return web.Invalid("password", lang.Get(r, "The image source password is not valid."))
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
		return web.Invalid("password", lang.Get(r, "Check out the store's private key."))
	case errors.Is(err, koalasource.ErrRevision):
		return web.Invalid("revision", lang.Get(r, "The FTPS configuration has changed. Reload the page."))
	case errors.Is(err, koalasource.ErrPassword):
		return web.Invalid("password", lang.Get(r, "Enter the Koala image source password."))
	case err != nil:
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Source images Koala saved."))
	return web.RedirectRoute("settings.koala")
}
