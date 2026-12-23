package moduleretries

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
	"app/support/moduleinstall"
)

type form struct {
	releaseagent.ModuleRetry
	Password string `json:"password"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Attempt, rule.Required, rule.Min(64), rule.Max(64)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
	)
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if !input.ModuleRetry.Valid() {
		return web.Invalid("attempt", lang.Get(r, "Reload the page to retry the operation."))
	}
	var requestError error
	socket := services.From(r).Updates.Socket
	if err := moduleinstall.WithOwner(r, models.CurrentUser(r), input.Password, func(ctx context.Context, current moduleinstall.Settings) error {
		status, err := releaseagent.ReadModuleStatus(ctx, socket)
		if err != nil {
			requestError = err
			return nil
		}
		if status.Job == nil || status.Retry == nil || status.Retry.Attempt != input.Attempt {
			requestError = releaseagent.ErrConflict
			return nil
		}
		if current.Mode == moduleinstall.CLI && status.Job.Proposal.ChangesPackage() {
			return current.RequirePanel(r)
		}
		if err := moduleinstall.CheckModuleWork(ctx, status.Job.Proposal, "attempt"); err != nil {
			return err
		}
		requestError = releaseagent.RetryModule(ctx, socket, input.ModuleRetry)
		return nil
	}); err != nil {
		return web.Fail(err)
	}
	switch {
	case errors.Is(requestError, releaseagent.ErrConflict):
		return web.Invalid("attempt", lang.Get(r, "The operation can no longer be repeated. Update the status of the modules."))
	case requestError != nil:
		return web.Invalid("attempt", lang.Get(r, "The module supervisor is not available."))
	default:
		if r.ExpectsJSON() {
			return web.JSON(map[string]string{"phase": releaseagent.Queued}).WithStatus(http.StatusAccepted).
				WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
