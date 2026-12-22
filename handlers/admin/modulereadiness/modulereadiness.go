package modulereadiness

import (
	"errors"

	"go.laravel.com/lang"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/internal/releaseagent"
	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/adminaccess"
)

type form struct {
	releaseagent.ModuleReadinessChange
	Password string `json:"password"`
}

func (f *form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ID, rule.Required, rule.Max(40)),
		rule.Field(&f.Password, rule.Required, rule.Max(1024)),
	)
}

func Update(r *web.Request) *web.Response {
	input, err := r.Validate[form]()
	if err != nil {
		return web.Fail(err)
	}
	if shopmodules.Capability(input.ID) == "" {
		return web.Invalid("id", lang.Get(r, "Select a valid module."))
	}
	if !input.ModuleReadinessChange.Valid() {
		return web.Invalid("required", lang.Get(r, "Reload the page and select module availability."))
	}
	if err := adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	err = releaseagent.UpdateModuleReadiness(r, services.From(r).Updates.Socket, input.ModuleReadinessChange)
	switch {
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("required", lang.Get(r, "The module has changed or there is already an ongoing operation."))
	case err != nil:
		return web.Invalid("required", lang.Get(r, "Module availability configuration is not available."))
	default:
		if r.ExpectsJSON() {
			return web.NoContent().WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
