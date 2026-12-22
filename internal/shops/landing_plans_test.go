package shops

import (
	"strings"
	"testing"
)

func TestLandingOffersAndDemo(t *testing.T) {
	c := LandingDefaults()
	plans := InitialPlanDrafts()
	var offers []publicPlan
	for _, code := range []string{"start", "pro", "business"} {
		offers = append(offers, landingOffer(code, plans[code].Terms, c.Text["email"]))
	}
	for origin, demo := range map[string]string{"http://retepromo.localhost:8000/": "http://demo.localhost:8000/", "https://retepromo.com/": "https://demo.retepromo.com/"} {
		snap, err := c.render(origin, false, offers...)
		if err != nil {
			t.Fatal(err)
		}
		html := string(snap.html)
		if strings.Count(html, `href="`+demo+`" target="_blank" rel="noopener noreferrer"`) != 2 || strings.Count(html, "Guarda la demo") != 2 {
			t.Error("demo links", origin)
		}
		for _, want := range []string{"29 €", "99 €", "249 €", "2.490 €", "Risparmi 58 €", "Risparmi 198 €", "Risparmi 498 €", "100.000", "50 GiB", "30 giorni", "%20Pro%20"} {
			if !strings.Contains(html, want) {
				t.Error("missing", want)
			}
		}
		for _, private := range []string{"199", "2.388", "minimum", "Koala", "koala-import", "ZgotmplZ", "Richiedi una demo"} {
			if strings.Contains(html, private) {
				t.Error("unexpected", private)
			}
		}
		if strings.Contains(string(snap.withoutPlans), "249 €") {
			t.Error("fallback includes prices")
		}
	}
}

func TestLandingCustomTerms(t *testing.T) {
	c := LandingDefaults()
	terms := InitialPlanDrafts()["business"].Terms
	terms.Name = "Test <&>"
	terms.TrialDays = 0
	terms.Modules = nil
	terms.Rates = map[string]PlanRate{Annual: {Mode: "fixed", Cents: 123456}}
	terms.Limits["products"] = PlanLimit{}
	p := landingOffer("custom", terms, c.Text["email"])
	if p.Catalog || p.Configurator || p.Annual.Savings != "" || p.Monthly.Link != "" || p.Resources[0].Value != "Illimitati" {
		t.Fatal(p)
	}
	snap, err := c.render("https://example.com/", false, p)
	if err != nil {
		t.Fatal(err)
	}
	html := string(snap.html)
	if !strings.Contains(html, "1.234,56 €") || !strings.Contains(html, "Test &lt;&amp;&gt;") || strings.Contains(html, `name="billing"`) || strings.Contains(html, "Prova gratis") {
		t.Fatal("annual-only plan")
	}
}
