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
		message = "Configura il feed e la chiave pubblica prima di avviare il controllo."
	case errors.Is(err, releasefeed.ErrUnavailable):
		message = "Il feed degli aggiornamenti non è raggiungibile."
	case errors.Is(err, releasefeed.ErrReplay):
		message = "La sequenza ricevuta confligge con l’ultima release verificata."
	case errors.Is(err, releasefeed.ErrSignature), errors.Is(err, releasefeed.ErrFormat):
		message = "La firma o il contenuto del catalogo non è valido per questo canale."
	default:
		return web.Fail(err)
	}
	if message != "" {
		inertia.Flash(r, "toast", map[string]string{"type": "error", "message": message})
	}
	return web.RedirectRoute("updates")
}
