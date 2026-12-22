package shops

import (
	"bytes"
	"context"
	"embed"
	"html/template"
	"net/http"
	"strings"
)

const landingEmail = "info@retepromo.com"

//go:embed landing
var landingFiles embed.FS

var landingPage = template.Must(template.ParseFS(landingFiles, "landing/index.html"))

type landingSnapshot struct {
	html, withoutPlans []byte
	local, fallback    map[string][]byte
}

func (n *Network) renderLanding(ctx context.Context) (*landingSnapshot, error) {
	var offers []publicPlan
	if n.registry != nil {
		rows, err := n.registry.Query(ctx, `SELECT p.code,r.terms FROM public.managed_plans p JOIN public.managed_plan_revisions r ON r.plan_id=p.id AND r.revision=p.published WHERE NOT p.archived AND r.visible ORDER BY r.position,p.code`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			var t PlanTerms
			if err = rows.Scan(&code, &t); err != nil {
				return nil, err
			}
			offers = append(offers, landingOffer(code, t))
		}
		if err = rows.Err(); err != nil {
			return nil, err
		}
	}
	return renderLandingPage(n.PublicSiteURL(), offers...)
}

func renderLandingPage(origin string, offers ...publicPlan) (*landingSnapshot, error) {
	// The local landing has a retepromo alias, but the demo is a shop on localhost.
	scheme, host, _ := strings.Cut(origin, "://")
	if strings.HasPrefix(host, "retepromo.localhost:") || host == "retepromo.localhost/" {
		host = strings.TrimPrefix(host, "retepromo.")
	}
	view := struct {
		Origin, DemoURL, Email            string
		Offers                            []publicPlan
		HasMonthly, HasAnnual, HasSupport bool
	}{Origin: origin, DemoURL: scheme + "://demo." + host, Email: landingEmail, Offers: offers}
	for _, p := range offers {
		view.HasMonthly = view.HasMonthly || p.Monthly.Price != ""
		view.HasAnnual = view.HasAnnual || p.Annual.Price != ""
		view.HasSupport = view.HasSupport || p.Support != ""
	}
	var page bytes.Buffer
	if err := landingPage.Execute(&page, view); err != nil {
		return nil, err
	}
	snapshot := &landingSnapshot{html: page.Bytes()}
	if len(offers) > 0 {
		view.Offers = nil
		var fallback bytes.Buffer
		if err := landingPage.Execute(&fallback, view); err != nil {
			return nil, err
		}
		snapshot.withoutPlans = fallback.Bytes()
	}
	snapshot.local = landingVersions(snapshot.html)
	snapshot.fallback = landingVersions(snapshot.withoutPlans)
	return snapshot, nil
}

func serveLanding(w http.ResponseWriter, r *http.Request, snapshot *landingSnapshot) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	switch r.URL.Path {
	case "/":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		code := r.URL.Query().Get("lang")
		body := snapshot.local[code]
		if len(body) == 0 {
			code = "it"
			body = snapshot.html
		}
		w.Header().Set("Content-Language", code)
		if r.Method == http.MethodGet {
			_, _ = w.Write(body)
		}
	case "/retepromo/site.css", "/retepromo/site.js", "/retepromo/gadget.webp":
		w.Header().Set("Cache-Control", "public, max-age=300")
		http.ServeFileFS(w, r, landingFiles, "landing/"+r.URL.Path[len("/retepromo/"):])
	default:
		http.NotFound(w, r)
	}
}
