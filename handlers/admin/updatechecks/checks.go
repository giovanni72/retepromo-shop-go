package updatechecks

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"app/internal/releasefeed"
	"app/services"
	"app/support/appupdates"
)

func Store(r *web.Request) *web.Response {
	err := services.From(r).Updates.Refresh(r)
	var message string
	switch {
	case err == nil:
		inertia.Flash(r, "toast", lang.Get(r, "Catalogue of verified updates."))
	case errors.Is(err, appupdates.ErrUnconfigured):
		message = lang.Get(r, "Configure the feed and public key before starting the check.")
	case errors.Is(err, releasefeed.ErrUnavailable):
		message = lang.Get(r, "The update feed is unreachable.")
	case errors.Is(err, releasefeed.ErrReplay):
		message = lang.Get(r, "The received sequence conflicts with the last verified release.")
	case errors.Is(err, releasefeed.ErrSignature), errors.Is(err, releasefeed.ErrFormat):
		message = lang.Get(r, "The catalog signature or content is not valid for this channel.")
	default:
		return web.Fail(err)
	}
	if message != "" {
		inertia.Flash(r, "toast", map[string]string{"type": "error", "message": message})
	}
	return web.RedirectRoute("updates")
}
