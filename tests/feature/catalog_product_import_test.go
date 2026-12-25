package feature_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/tests"
)

func TestCatalogImportReviewsNormalizedVariantsAndNeverOverwrites(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const path = productsPath + "/import"
	admin.Get(path).AssertInertia("Admin/Catalog/Import")
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Rosso"}}).AssertRedirect("/admin/catalog/options")
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	value := catalogID(t, admin, "catalog_option_values", "name", "Rosso")
	if _, err := db.Exec(admin.Context(), `INSERT INTO catalog_categories(id,name,slug) VALUES(701,'Felpe','felpe'),(702,'Sport','sport')`); err != nil {
		t.Fatal(err)
	}
	payload := fmt.Sprintf(`[{"name":"Set prova","category_ids":[701,702,701],"model":"set-a","slug":"set-a","price":"10","stock":7,"minimum_quantity":1,"packs":1,"option_ids":[%d],
 "variants":[{"sku":"set-a-red","price":"12,20","stock":7,"active":true,"value_ids":[%d]}]}]`, option, value)
	invalid := strings.Replace(payload, fmt.Sprintf("value_ids\":[%d]", value), `value_ids":[99999]`, 1)
	admin.PostJSON(path+"/preview", map[string]any{"payload": invalid}).AssertUnprocessable()
	preview := admin.PostJSON(path+"/preview", map[string]any{"payload": payload}).AssertOK().AssertJSONPath("summary.0.model", "SET-A")
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "SET-A"})
	var parsed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(preview.Body), &parsed); err != nil || parsed.Token == "" {
		t.Fatalf("anteprima senza token: %v", err)
	}
	admin.PostJSON(path, map[string]any{"payload": strings.Replace(payload, "Set prova", "Sostituzione", 1), "import_token": parsed.Token}).AssertUnprocessable()
	data := map[string]any{"payload": payload, "import_token": parsed.Token}
	admin.PostJSON(path, data).AssertRedirect(productsPath)
	id := catalogID(t, admin, "catalog_products", "model", "SET-A")
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": id, "category_id": 701})
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": id, "category_id": 702})
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "status": "draft", "stock": 0})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"product_id": id, "sku": "SET-A-RED", "stock": 7, "price_cents": 1220})
	admin.AssertDatabaseHas("catalog_product_options", db.Values{"product_id": id, "option_id": option})
	admin.PostJSON(path, data).AssertUnprocessable()
}
