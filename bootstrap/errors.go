package bootstrap

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func errorContext(area string) web.Middleware {
	return web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		res := next(r)
		if res.Status >= 400 && res.Cause() != nil && !r.ExpectsJSON() {
			inertia.Share(r, "errorArea", area)
			inertia.Share(r, "errorMethod", r.Method)
			if res.Status >= 500 {
				inertia.Share(r, "errorReference", r.ID())
			}
			res.WithHeader("Cache-Control", "no-store")
		}
		return res
	})
}
