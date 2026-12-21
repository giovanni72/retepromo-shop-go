package shops

import (
	"embed"
	"html/template"
	"net/http"
)

//go:embed landing
var landingFiles embed.FS

var landingPage = template.Must(template.ParseFS(landingFiles, "landing/index.html"))

func serveLanding(w http.ResponseWriter, r *http.Request, origin string) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Language", "it")
		if r.Method == http.MethodGet {
			_ = landingPage.Execute(w, origin)
		}
	case "/retepromo/site.css", "/retepromo/site.js", "/retepromo/gadget.webp":
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeFileFS(w, r, landingFiles, "landing/"+r.URL.Path[len("/retepromo/"):])
	default:
		http.NotFound(w, r)
	}
}
