package modulereadiness

import (
	"errors"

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
		return web.Invalid("id", "Seleziona un modulo valido.")
	}
	if !input.ModuleReadinessChange.Valid() {
		return web.Invalid("required", "Ricarica la pagina e seleziona la disponibilità del modulo.")
	}
	if err := adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	err = releaseagent.UpdateModuleReadiness(r, services.From(r).Updates.Socket, input.ModuleReadinessChange)
	switch {
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("required", "Il modulo è cambiato o c’è già un’operazione in corso. Aggiorna lo stato.")
	case err != nil:
		return web.Invalid("required", "La configurazione di disponibilità dei moduli non è disponibile.")
	default:
		if r.ExpectsJSON() {
			return web.NoContent().WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
