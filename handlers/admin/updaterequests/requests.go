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
		inertia.Flash(r, "toast", map[string]string{"type": "error", "message": lang.Get(r, "The candidate or its status changed. Check for updates again.")})
	case errors.Is(err, releaseagent.ErrOffline):
		inertia.Flash(r, "toast", map[string]string{"type": "error", "message": lang.Get(r, "The update supervisor is unreachable.")})
	default:
		return web.Fail(err)
	}
	return web.RedirectRoute("updates")
}
