package moduleoperations

import (
	"errors"
	"net/http"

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
		return web.Invalid("id", "Seleziona un modulo valido.")
	}
	if !input.ModuleProposal.Valid() || input.ModuleProposal.ChangesPackage() {
		return web.Invalid("action", "Ricarica la pagina e seleziona un’operazione disponibile.")
	}
	if err := adminaccess.ConfirmOwner(r, models.CurrentUser(r), input.Password); err != nil {
		return web.Fail(err)
	}
	if err := moduleinstall.CheckPaymentWork(r, input.ModuleProposal, "action"); err != nil {
		return web.Fail(err)
	}
	err = releaseagent.SubmitModule(r, services.From(r).Updates.Socket, input.ModuleProposal)
	switch {
	case errors.Is(err, releaseagent.ErrConflict):
		return web.Invalid("action", "Il modulo è cambiato o c’è già un’operazione in corso. Aggiorna lo stato.")
	case err != nil:
		return web.Invalid("action", "Il supervisore dei moduli non è disponibile.")
	default:
		if r.ExpectsJSON() {
			return web.JSON(map[string]string{"phase": releaseagent.Queued}).WithStatus(http.StatusAccepted).
				WithHeader("Cache-Control", "no-store")
		}
		return web.RedirectRoute("modules")
	}
}
