package updaterequests

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/internal/releaseagent"
	"app/services"
	"app/support/appupdates"
)

func Store(r *web.Request) *web.Response {
	var approval releaseagent.Proposal
	if err := r.BindInto(&approval); err != nil || !approval.Valid() {
		return web.Invalid("digest", lang.Get(r, "Select a verified release."))
	}
	err := services.From(r).Updates.Approve(r, approval)
	switch {
	case err == nil:
		inertia.Flash(r, "toast", lang.Get(r, "Request for installation accepted."))
	case errors.Is(err, appupdates.ErrStale), errors.Is(err, releaseagent.ErrConflict):
		inertia.Flash(r, "toast", map[string]string{"type": "error", "message": "Il candidato o lo stato è cambiato. Controlla di nuovo gli aggiornamenti."})
	case errors.Is(err, releaseagent.ErrOffline):
		inertia.Flash(r, "toast", map[string]string{"type": "error", "message": "Il supervisore degli aggiornamenti non è raggiungibile."})
	default:
		return web.Fail(err)
	}
	return web.RedirectRoute("updates")
}
