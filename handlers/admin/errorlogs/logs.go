package errorlogs

import (
	"errors"
	"io/fs"
	"net/http"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
	"app/support/errorjournal"
)

func Index(r *web.Request) *web.Response {
	journal := services.From(r).ErrorJournal
	if !journal.Enabled() {
		return web.Abort(http.StatusNotFound)
	}
	var filters struct {
		Date   string `json:"date"`
		Before *int64 `json:"before"`
	}
	if err := r.QueryInto(&filters); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	page, err := journal.Read(r, filters.Date, filters.Before)
	switch {
	case errors.Is(err, errorjournal.ErrInvalid):
		return web.Abort(http.StatusBadRequest)
	case errors.Is(err, fs.ErrNotExist):
		return web.Abort(http.StatusNotFound)
	case err != nil:
		return web.Abort(http.StatusServiceUnavailable)
	}
	return inertia.Render("Admin/ErrorLogs", inertia.Props{"journal": page})
}
