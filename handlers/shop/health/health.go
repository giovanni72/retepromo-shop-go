package health

import (
	"net/http"

	"go.laravel.com/web"

	"app/services"
	"app/support/operations"
)

func Live(*web.Request) *web.Response {
	return web.Text("alive\n")
}

func Ready(r *web.Request) *web.Response {
	if operations.Blocked(operations.Infrastructure(r)) || !services.From(r).ModulesReady(r) {
		return web.Text("not ready\n").WithStatus(http.StatusServiceUnavailable)
	}
	return web.Text("ready\n")
}
