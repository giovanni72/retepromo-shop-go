package modulepackageapprovals

import (
	"context"
	"errors"
	"net/http"

	"go.laravel.com/lang"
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
	if err := settings.RequirePanel(r); err != nil {
		return web.Fail(err)
	}
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r)
	var requestError error
	if err := moduleinstall.WithOwner(r, actor, input.Password, func(ctx context.Context, current moduleinstall.Settings) error {
		if err := current.RequirePanel(r); err != nil {
			return err
		}
		approval := releaseagent.PackageApproval{Token: input.Token, Owner: current.PreviewOwner(r, actor)}
		if !approval.Valid() {
			return catalog.Invalid("token", lang.Get(r, "Charge the package again and check the preview."))
		}
		requestError = releaseagent.ApproveModulePackage(ctx, services.From(ctx).Updates.Socket, approval)
		return nil
	}); err != nil {
		return web.Fail(err)
	}
	switch {
	case errors.Is(requestError, releaseagent.ErrConflict):
		return web.Invalid("token", lang.Get(r, "The preview has expired, the module has changed or there is already an ongoing operation."))
	case requestError != nil:
		return web.Invalid("token", lang.Get(r, "Package supervisor is not available."))
	default:
		if r.ExpectsJSON() {
			return web.JSON(map[string]string{"phase": releaseagent.Queued}).WithStatus(http.StatusAccepted).
				WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
