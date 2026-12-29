package feature_test

import (
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"app/internal/shopmodules"
	"app/services"
	"app/support/catalog"
	"app/tests"
)

// Optional oMLX test with a catalogue-only demo snapshot. Stock is read from
// the snapshot, so the positive controls use the unfiltered accessory searches.
func TestAIHeaderDemoCatalogue(t *testing.T) {
	path := os.Getenv("REMO_SEARCH_CATALOGUE")
	if path == "" {
		t.Skip("requires the local demo catalogue and oMLX")
	}
	shop := tests.New(t)
	loadRemoCatalogue(t, shop.Context(), path)
	services.From(shop.Context()).AISearch = true
	worker := localRemoWorker(t)
	cases := []struct {
		query, color, want, reject string
		available                  bool
	}{
		{"borracce blu disponibili", "blue", "", "PRM-PC497", true},
		{"borracce disponibili", "", "", "PRM-PC497", true},
		{"borracce rosse", "red", "", "PRM-PC497", false},
		{"portabicchiere blu disponibile", "blue", "PRM-PC497", "", true},
		{"tazze disponibili", "", "", "PRM-AS400", true},
		{"astucci per tazze", "", "PRM-AS400", "", false},
		{"penne blu disponibili", "blue", "", "PRM-PH553", true},
		{"zaini neri disponibili", "black", "", "PRM-PG267", true},
		{"blue water bottles in stock", "blue", "", "PRM-PC497", true},
		{"cerco un portabicchiere", "", "PRM-PC497", "", false},
	}
	for i, model := range shopmodules.AIModels() {
		for j, tc := range cases {
			t.Run(model+"/"+tc.query, func(t *testing.T) {
				browser := shop.WithIP(fmt.Sprintf("192.0.2.%d", i*len(cases)+j+1))
				vocab := browser.PostJSON("/ai-search", map[string]string{"locale": "it", "q": tc.query}).AssertOK().JSON[struct {
					Input      shopmodules.SearchInput `json:"input"`
					Brands     map[string]string       `json:"brands"`
					Categories map[string]string       `json:"categories"`
				}]()
				if !vocab.Input.Valid() || vocab.Input.Query != tc.query {
					t.Fatal("invalid vocabulary", vocab.Input.Query)
				}
				out, err := worker.Generate(t.Context(), shopmodules.AIInput{Model: model, Scope: "@catalog", Search: &vocab.Input})
				if err != nil {
					stats, _ := worker.Stats(t.Context(), "@catalog")
					t.Fatal(err, stats)
				}
				f := out.Filters
				term, cat := catalog.ResolveProductSearch(tc.query, f.Term, f.Category)
				params := url.Values{"header": {"true"}, "q": {term}, "per_page": {"96"}, "category": {vocab.Categories[cat]}, "brand": {vocab.Brands[f.Brand]}, "color": {f.Color}, "available": {fmt.Sprint(f.Available)}}
				if cat != "" && !strings.Contains(strings.ToLower(tc.query), strings.ToLower(cat)) {
					params.Set("inferred", "true")
				}
				result := browser.Get("/search?" + params.Encode()).AssertOK()
				items := result.Prop[[]catalogueHit]("products.data")
				models := make([]string, len(items))
				for i, item := range items {
					models[i] = item.Model
				}
				t.Logf("%s | %s | %+v -> %q %q | %d | %s", model, tc.query, *f, term, cat, len(models), strings.Join(models, ","))
				if f.Color != tc.color || f.Available != tc.available || len(models) == 0 || slices.Contains(models, tc.reject) || tc.want != "" && !slices.Equal(models, []string{tc.want}) {
					t.Error("unexpected filters or products")
				}
			})
		}
	}
}
