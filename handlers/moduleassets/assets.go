package moduleassets

import (
	"net/http"

	"go.laravel.com/web"

	"app/services"
)

func Show(r *web.Request) *web.Response {
	svc := services.From(r)
	client := svc.ModuleConfigurator
	digest := r.PathValue("digest")
	embedded := services.EmbeddedViews != nil && svc.ConfiguratorViews() == services.EmbeddedViews && services.EmbeddedViews.Digest == digest
	if !embedded && (client == nil || client.Extension().Digest != digest) {
		return web.Abort(http.StatusNotFound)
	}
	name := r.PathValue("file")
	var mime string
	switch name {
	case "current":
		views := svc.ConfiguratorViews()
		if views == nil || views.Digest != digest || svc.ConfiguratorState(r) != "ready" {
			return web.Abort(http.StatusConflict)
		}
		return web.Text(digest).WithHeader("Cache-Control", "private, no-store")
	case "pilot.js":
		mime = "text/javascript; charset=utf-8"
	case "pilot.css":
		mime = "text/css; charset=utf-8"
	default:
		return web.Abort(http.StatusNotFound)
	}
	data := services.EmbeddedAssets[name]
	var err error
	if !embedded {
		data, err = client.Asset(r, name)
	}
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	return web.Text(string(data)).WithHeader("Content-Type", mime).WithHeader("X-Content-Type-Options", "nosniff").WithHeader("Cache-Control", "private, max-age=31536000, immutable")
}
