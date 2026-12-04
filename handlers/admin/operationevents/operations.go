package operationevents

import (
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

type operation struct {
	ID              int64     `json:"id"`
	CreatedAt       time.Time `json:"created_at"`
	Area            string    `json:"area"`
	Resource        string    `json:"resource"`
	ResourceKey     string    `json:"resource_key"`
	Action          string    `json:"action"`
	AdministratorID *int64    `json:"administrator_id"`
}

func Index(r *web.Request) *web.Response {
	var filters struct {
		Area string `json:"area"`
		Page *int   `json:"page"`
	}
	if err := r.QueryInto(&filters); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	if filters.Page != nil && (*filters.Page < 1 || *filters.Page > 1_000_000) {
		return web.Abort(http.StatusBadRequest)
	}
	query := db.Table("operation_events")
	switch filters.Area {
	case "":
	case "orders", "catalog", "pages", "settings", "access":
		query = query.WhereEq("area", filters.Area)
	default:
		return web.Abort(http.StatusBadRequest)
	}
	events, err := query.OrderByDesc("id").Paginate[operation](r, r.Page(20))
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Operations", inertia.Props{"events": events.WithQueryString(), "area": filters.Area})
}
