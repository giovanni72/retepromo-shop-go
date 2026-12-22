package moduleoperations

import (
	"errors"
	"net/http"

	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/moduleinstall"
)

type form struct {
	releaseagent.ModuleProposal
	Password string `json:"password"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ID, rule.Required, rule.Max(40)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
	)
}

func Store(r *web.Request) *web.Response {
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if shopmodules.Capability(input.ID) == "" {
		return web.Invalid("id", lang.Get(r, "Select a valid module."))
	}
	if !input.ModuleProposal.Valid() || input.ModuleProposal.ChangesPackage() {
		return web.Invalid("action", lang.Get(r, "Reload the page and select an available operation."))
	}
	if err := adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	if err := moduleinstall.CheckModuleWork(r, input.ModuleProposal, "action"); err != nil {
		return web.Fail(err)
	}
	err = releaseagent.SubmitModule(r, services.From(r).Updates.Socket, input.ModuleProposal)
	switch {
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("action", lang.Get(r, "The module has changed or there is already an ongoing operation."))
	case err != nil:
		return web.Invalid("action", lang.Get(r, "The module supervisor is not available."))
	default:
		if r.ExpectsJSON() {
			return web.JSON(map[string]string{"phase": releaseagent.Queued}).WithStatus(http.StatusAccepted).
				WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
