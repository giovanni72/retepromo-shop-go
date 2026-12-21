package shops

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

type centralSites struct {
	base, legacy, scheme string
	gate                 *CatalogGate
}

func (n *Network) SplitCentral(gate *CatalogGate) error {
	base := strings.ToLower(n.central.Host)
	if n.central.Hostname() == "localhost" {
		base = "retepromo." + base
	}
	n.surfaces = &centralSites{base, strings.ToLower(n.central.Host), n.central.Scheme + "://", gate}
	for domain := range n.stores {
		if n.reserved(domain) {
			return errors.New("dominio negozio riservato al centrale: " + domain)
		}
	}
	return nil
}

func (n *Network) reserved(domain string) bool {
	if strings.EqualFold(domain, n.central.Hostname()) {
		return true
	}
	if n.surfaces == nil {
		return false
	}
	base, _, _ := strings.Cut(n.surfaces.base, ":")
	if domain == base {
		return true
	}
	for _, prefix := range []string{"www", "admin", "catalogo", "demo", "api", "cdn", "media", "support", "docs", "status"} {
		if domain == prefix+"."+base {
			return true
		}
	}
	return false
}

func (s *centralSites) dispatch(w http.ResponseWriter, r *http.Request, next http.Handler, t *traffic) bool {
	host, p := strings.ToLower(r.Host), r.URL.Path
	admin := "admin." + s.base
	catalog := "catalogo." + s.base
	if host != s.base && host != s.legacy && host != "www."+s.base && host != admin && host != catalog {
		return false
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if strings.Contains(p, "\\") || (p != "/" && strings.TrimSuffix(p, "/") != path.Clean(p)) || r.URL.RawPath != "" && strings.Contains(strings.ToLower(r.URL.RawPath), "%2f") {
		http.NotFound(w, r)
		return true
	}
	read := r.Method == "GET" || r.Method == "HEAD"
	panel := p == "/admin" || strings.HasPrefix(p, "/admin/")
	switch {
	case read && (p == "/health/live" || p == "/health/ready" || p == "/maintenance/status"):
		t.serve(w, r, next)
	case host == admin && p == "/admin/open-catalog" && s.gate != nil:
		s.openCatalog(w, r)
	case host == catalog && s.gate != nil:
		s.catalog(w, r, next, t)
	case host == catalog:
		http.Error(w, "Catalogo riservato", 403)
	case host == admin && (panel || read && strings.HasPrefix(p, "/build/")):
		t.serve(w, r, next)
	case host == admin && p == "/" && read:
		http.Redirect(w, r, "/admin", 302)
	case read && (panel || p == "/setup"):
		if p == "/setup" {
			p = "/admin/setup"
		}
		http.Redirect(w, r, s.scheme+admin+(&url.URL{Path: p, RawQuery: r.URL.RawQuery}).RequestURI(), 302)
	case read && host == "www."+s.base:
		http.Redirect(w, r, s.scheme+s.base+r.URL.RequestURI(), 301)
	case read && p == "/" && host != admin:
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, `<!doctype html><html lang="it"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>RetePromo</title><style>body{margin:12vw;background:#faf9f6;color:#142942;font:1.3rem/1.5 system-ui}strong{color:#bd2538}h1{font-size:clamp(2rem,5vw,5rem);line-height:1.06;max-width:18ch;letter-spacing:-.05em}p{max-width:48ch}</style><main><strong>RetePromo</strong><h1>Il tuo negozio di prodotti promozionali</h1><p>Gestisci il catalogo, configura le personalizzazioni di stampa e prepara preventivi per i tuoi clienti in un’unica piattaforma.</p></main></html>`)
	default:
		http.NotFound(w, r)
	}
	return true
}

func (n *Network) PublicSiteURL() string {
	if n.surfaces == nil {
		return ""
	}
	return n.surfaces.scheme + n.surfaces.base + "/"
}
