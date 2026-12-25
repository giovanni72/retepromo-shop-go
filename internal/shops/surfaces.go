package shops

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
)

type centralSites struct {
	base, legacy, scheme string
	gate                 *CatalogGate
	assistantReady       func(context.Context) bool
	search               func(http.ResponseWriter, *http.Request, *traffic, http.Handler)
	landing              atomic.Pointer[landingSnapshot]
	branding             atomic.Pointer[centralBranding]
	publish              sync.Mutex
	plansPending         atomic.Bool
}

func (n *Network) SplitCentral(gate *CatalogGate) error {
	base := strings.ToLower(n.central.Host)
	if n.central.Hostname() == "localhost" {
		base = "retepromo." + base
	}
	n.surfaces = &centralSites{base: base, legacy: strings.ToLower(n.central.Host), scheme: n.central.Scheme + "://", gate: gate, search: n.catalogSearch, assistantReady: n.catalogAssistantReady}
	snapshot, err := n.renderLanding(n.life)
	if err != nil {
		return err
	}
	n.surfaces.landing.Store(snapshot)
	if n.registry != nil && n.life != nil {
		n.tasks.Go(n.retryPublicPlans)
	}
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
	case read && (host == admin || host == s.base || host == s.legacy) && s.serveBranding(w, r, host == admin):
		return true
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
	case read && (host == s.base || host == s.legacy):
		serveLanding(w, r, s.landing.Load())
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
