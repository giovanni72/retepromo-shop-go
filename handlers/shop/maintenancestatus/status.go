package maintenancestatus

import (
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/maintenance"
	"app/support/storecontent"
)

func Show(r *web.Request) *web.Response {
	enabled, err := storecontent.IdentityTable.WhereEq("id", 1).Value[bool](db.Writer(r), "maintenance_enabled")
	if err != nil || enabled {
		return web.NoContent().WithStatus(http.StatusServiceUnavailable).WithHeader("Retry-After", maintenance.RetryAfter)
	}
	return web.NoContent()
}
