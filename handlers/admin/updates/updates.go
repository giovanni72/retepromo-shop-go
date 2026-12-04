package updates

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
)

func Show(r *web.Request) *web.Response {
	status, err := services.From(r).Updates.Status(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Updates", inertia.Props{"update": status})
}
