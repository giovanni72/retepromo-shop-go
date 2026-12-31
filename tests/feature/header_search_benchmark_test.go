package feature_test

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/services"
	"app/tests"
)

// An opt-in HTTP comparison. Keep the same fixtures, requests and number of passes on both revisions.
func TestHeaderSearchComparison(t *testing.T) {
	if os.Getenv("SHOP_SEARCH_COMPARISON") != "1" {
		t.Skip("set SHOP_SEARCH_COMPARISON=1 to measure header search")
	}
	for _, sample := range []string{"synthetic", "apparel"} {
		t.Run(sample, func(t *testing.T) {
			shop := tests.New(t)
			ctx := shop.Context()
			services.From(ctx).AISearch = false
			shop.Get("/ai-search").AssertNotFound()
			queries := []string{"borraccia", "borracce", "borraccia acciaio", "acciaio borraccia", "borracce blu disponibili", "borraccia termica 500ml", "borraccia alluminio 750 ml", "magliette rosse", "rosse magliette", "magliete", "tshirt", "t-shirt 180 g", "penne", "penna metallo", "felpa Russell", "shopper cotone naturale", "zaino porta pc", "powerbank", "pen drive", "BT-1", "BT1", "TS-3-802-806", "felpe blu XL disponibili", "inesistentexyz"}
			if sample == "synthetic" {
				script, err := os.ReadFile("../fixtures/header-search.sql")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = db.Exec(ctx, string(script)); err != nil {
					t.Fatal(err)
				}
			} else {
				path := os.Getenv("SHOP_SEARCH_APPAREL")
				if path == "" {
					t.Skip("optional local apparel fixture")
				}
				file, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var data struct {
					Items [][]any `json:"items"`
				}
				if err = json.Unmarshal(file, &data); err != nil {
					t.Fatal(err)
				}
				ids := map[string]int64{}
				for i, row := range data.Items {
					if len(row) < 12 {
						t.Fatal("missing apparel columns")
					}
					brand := fmt.Sprint(row[2])
					if ids[brand] == 0 {
						ids[brand], err = db.Table("catalog_brands").InsertGetID(ctx, db.Values{"name": brand, "slug": fmt.Sprintf("brand-%d", i)})
						if err != nil {
							t.Fatal(err)
						}
					}
					if err = db.Table("catalog_products").Insert(ctx, db.Values{"name": row[0], "model": row[1], "description": row[11], "slug": fmt.Sprintf("garment-%d", i), "status": "published", "tax_class_id": 1, "brand_id": ids[brand]}); err != nil {
						t.Fatal(err)
					}
				}
				queries = []string{"felpa", "felpe", "felpa Russell", "felpe cotone", "felpa zip cappuccio", "cotone felpa", "polo", "polo Russell", "polo cotone", "t-shirt", "tshirt", "magliette", "magliete", "magliette cotone", "t-shirt bambino", "t-shirt Fruit of The Loom", "giacca", "giacche", "giacca poliestere", "giacca B&C", "cotone", "Babybugz", "CMC-BCWG003", "CMCBCWG003"}
			}
			for pass := 0; pass <= 5; pass++ {
				for _, q := range queries {
					start := time.Now()
					response := shop.Get("/search?header=true&q=" + url.QueryEscape(q)).AssertOK().AssertInertia("Shop/Products/Index").AssertPropMissing("aiSearch")
					elapsed := time.Since(start)
					count := response.Prop[int]("products.total")
					first := "-"
					if count > 0 {
						first = strings.Split(response.Prop[string]("products.data.0.model"), "-")[0]
					}
					if pass > 0 {
						t.Logf("SEARCH|%s|%d|%s|%d|%s|%d", sample, pass, q, count, first, elapsed.Microseconds())
					}
				}
			}
		})
	}
}
