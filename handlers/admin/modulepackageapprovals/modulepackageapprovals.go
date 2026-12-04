package modulepackageapprovals

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/releaseagent"
	"app/models"
	"app/services"
	"app/support/catalog"
	"app/support/moduleinstall"
)

type form struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Token, rule.Required, rule.Min(64), rule.Max(64)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
	)
}

func Store(r *web.Request) *web.Response {
	settings, err := moduleinstall.Load(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := settings.RequirePanel(); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r)
	var requestError error
	if err := moduleinstall.WithOwner(r, actor, input.Password, func(ctx context.Context, current moduleinstall.Settings) error {
		if err := current.RequirePanel(); err != nil {
			return err
		}
		approval := releaseagent.PackageApproval{Token: input.Token, Owner: current.PreviewOwner(r, actor)}
		if !approval.Valid() {
			return catalog.Invalid("token", "Carica di nuovo il pacchetto e controlla l’anteprima.")
		}
		requestError = releaseagent.ApproveModulePackage(ctx, services.From(ctx).Updates.Socket, approval)
		return nil
	}); err != nil {
		return web.Fail(err)
	}
	switch {
	case errors.Is(requestError, releaseagent.ErrConflict):
		return web.Invalid("token", "L’anteprima è scaduta, il modulo è cambiato o c’è già un’operazione in corso.")
	case requestError != nil:
		return web.Invalid("token", "Il supervisore dei pacchetti non è disponibile.")
	default:
		if r.ExpectsJSON() {
			return web.JSON(map[string]string{"phase": releaseagent.Queued}).WithStatus(http.StatusAccepted).
				WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
