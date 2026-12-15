package feature_test

import (
	"context"
	"os"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/services"
	"app/tests"
)

const centralPath = "/admin/catalog/central"

func TestCentralImportUnavailableWithoutAssignment(t *testing.T) {
	shop := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": "product-configurator", shopmodules.RootEnv: os.Getenv("CENTRAL_TEST_ROOT")}))
	shop.Get(centralPath).AssertRedirect("/admin/login")
	owner := shop.Create(factories.User.State(factories.Admin))
	admin := shop.ActingAs(&owner)
	admin.Get(centralPath).AssertStatus(404)
	admin.PostJSON(centralPath, map[string]any{"id": 1, "action": "import"}).AssertStatus(404)
}

func TestCentralImportStandaloneModule(t *testing.T) {
	root := os.Getenv("CENTRAL_TEST_ROOT")
	if root == "" {
		t.Skip("run scripts/test-central-module.sh")
	}
	central := tests.New(t)
	tax := catalogID(t, central, "catalog_tax_classes", "name", "IVA 22% · IT")
	id, err := db.Table("catalog_products").InsertGetID(central.Context(), db.Values{"name": "Polo rossa", "model": "TEST-A", "slug": "test-a", "status": "published", "tax_class_id": tax, "price_cents": 1299, "stock": 12, "created_at": time.Now(), "updated_at": time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	tenant := labShop(t, 2)
	admin := tests.AdminOnSharedDatabase(t, tenant, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_ALLOWED_MODULES": shopmodules.CentralCatalog, shopmodules.RootEnv: root}))
	svc := services.From(admin.Context())
	if svc.ModuleConfigurator != nil || svc.ModuleCentral == nil || !svc.ModulesReady(admin.Context()) {
		t.Fatal("standalone module not ready")
	}
	svc.Central = &services.CentralCatalog{Context: func(context.Context) context.Context { return central.Context() }}
	guest := admin.Create(factories.User)
	admin.ActingAs(&guest).Get(centralPath).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(centralPath+"?q=Polo").AssertOK().AssertInertia("Admin/Catalog/Central").AssertProp("items.0.model", "TEST-A").AssertProp("centralCatalogEnabled", true)
	data := map[string]any{"id": id, "action": "import", "markup": 1001}
	admin.PostJSON(centralPath, data).AssertUnprocessable()
	data["markup"] = 20
	admin.PostJSON(centralPath, data).AssertOK().AssertJSONPath("created", true)
	admin.PostJSON(centralPath, data).AssertOK().AssertJSONPath("created", false)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-A", "price_cents": 1559, "status": "draft"})
	local := catalogID(t, admin, "catalog_products", "model", "TEST-A")
	admin.Get(centralPath).AssertProp("items.0.local_id", local)
	data["action"] = "sync"
	data["prices"] = true
	data["markup"] = 0
	admin.PostJSON(centralPath, data).AssertOK()
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "TEST-A", "price_cents": 1299})
	svc.ModuleCentral = nil
	admin.PostJSON(centralPath, data).AssertStatus(404)
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": local, "model": "TEST-A"})
}
