package diagnostics

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/support/operations"
)

func Show(r *web.Request) *web.Response {
	return inertia.Render("Admin/Diagnostics", inertia.Props{"report": operations.Inspect(r)})
}
