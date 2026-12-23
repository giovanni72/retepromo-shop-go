package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/models"
	"app/support/catalogimport"
	"app/tests"
	"go.laravel.com/db"
)

func TestShopLimitPausesAndResumesSameImport(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	if _, err := db.Exec(ctx, "INSERT INTO shop_resource_limits VALUES ('products',1,0,1,true,90)"); err != nil {
		t.Fatal(err)
	}
	const base = productsPath + "/import"
	const source = "quota-prova"
	request := previewSourceImport(t, admin, source, []map[string]any{sourcedProduct("1", "quota-uno"), sourcedProduct("2", "quota-due")})
	admin.PostJSON(base, request).AssertRedirectContains(base + "/jobs/")
	id := catalogID(t, admin, "catalog_import_jobs", "source", source)
	path := fmt.Sprintf("%s/jobs/%d", base, id)
	if err := catalogimport.Run(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "paused").AssertProp("job.pause_reason", "product_limit").AssertProp("totals.imported", 1).AssertProp("totals.pending", 1)
	admin.PostJSON(productsPath, catalogProductData("quota-tre", "QUOTA-TRE")).AssertUnprocessable().AssertJSONPath("errors.model.0", "Limite prodotti del piano raggiunto. Elimina una scheda o richiedi più spazio per il catalogo.")
	admin.AssertDatabaseCount("catalog_products", 1)
	if _, err := db.Exec(ctx, "UPDATE shop_resource_limits SET capacity=2 WHERE resource='products'"); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertRedirect(path)
	if err := catalogimport.Run(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "completed").AssertProp("totals.imported", 2)
	admin.AssertDatabaseCount("catalog_import_jobs", 1).AssertDatabaseCount("catalog_products", 2).AssertDatabaseCount("catalog_import_receipts", 2)
	admin.AssertDatabaseHas("shop_resource_limits", db.Values{"resource": "products", "used": 2})
}

func TestShopLimitActiveAdministrators(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	if _, err := db.Exec(ctx, "INSERT INTO shop_resource_limits VALUES ('admins',1,1,2,true,90)"); err != nil {
		t.Fatal(err)
	}
	const path = "/admin/settings/administrators"
	add := func(email string) map[string]any {
		return map[string]any{"name": "Ada", "email": email, "password": "Una-password-di-prova-2026", "role_id": models.OwnerRoleID}
	}
	admin.PostJSON(path, add("a@shop.test")).AssertRedirect(path)
	admin.PostJSON(path, add("b@shop.test")).AssertUnprocessable()
	id := catalogID(t, admin, "users", "email", "a@shop.test")
	url := fmt.Sprintf("%s/%d", path, id)
	admin.PutJSON(url, map[string]any{"active": false, "role_id": models.OwnerRoleID, "revision": 0}).AssertRedirect(path)
	admin.PostJSON(path, add("b@shop.test")).AssertRedirect(path)
	admin.PutJSON(url, map[string]any{"active": true, "role_id": models.OwnerRoleID, "revision": 1}).AssertUnprocessable()
	admin.AssertDatabaseHas("shop_resource_limits", db.Values{"resource": "admins", "used": 2})
	if _, err := db.Exec(ctx, "UPDATE shop_resource_limits SET blocking=false WHERE resource='admins'"); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(url, map[string]any{"active": true, "role_id": models.OwnerRoleID, "revision": 1}).AssertRedirect(path)
	admin.AssertDatabaseHas("shop_resource_limits", db.Values{"resource": "admins", "used": 3})
}
