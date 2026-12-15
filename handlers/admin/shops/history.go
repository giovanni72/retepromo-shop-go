package shops

import (
	"net/http"
	"slices"

	"go.laravel.com/web"

	"app/internal/shops"
	"app/services"
)

type DatabaseHistory struct{}

func (DatabaseHistory) Index(r *web.Request) *web.Response {
	network := services.From(r).Network
	if network == nil {
		return web.Abort(http.StatusNotFound)
	}
	filter, err := r.Query[struct {
		Domain  string `json:"domain"`
		Outcome string `json:"outcome"`
		Before  int64  `json:"before"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if filter.Domain != "" {
		filter.Domain, err = shops.Domain(filter.Domain)
		if err != nil {
			return web.Abort(http.StatusBadRequest)
		}
	}
	if filter.Before < 0 || !slices.Contains([]string{"", "failed", "created", "updated", "current", "incomplete"}, filter.Outcome) {
		return web.Abort(http.StatusBadRequest)
	}
	page, err := network.History(r, filter.Domain, filter.Outcome, filter.Before)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return web.JSON(page).WithHeader("Cache-Control", "no-store")
}
