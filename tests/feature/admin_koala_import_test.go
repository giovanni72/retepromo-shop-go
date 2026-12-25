package feature_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/catalogimport"
	"app/support/koalaimport"
	"app/support/koalasource"
	"app/tests"
)

func TestKoalaImportIndexRequiresAnImportPermission(t *testing.T) {
	client := tests.NewAdmin(t)
	services.From(client.Context()).Koala = koalasource.NewStore(config.NewEnv(nil), new(shopmodules.KoalaClient))
	const path = "/admin/catalog/import/koala"
	const roles = "/admin/settings/roles"
	client.Get(path).AssertRedirect("/admin/login")

	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.NewBrowser().ActingAs(&owner)
	admin.Get(path).AssertOK().AssertInertia("Admin/Catalog/KoalaImports")

	for _, permission := range []string{"products.import", "categories.write", "brands.write", "settings.read"} {
		admin.PostJSON(roles, map[string]any{"name": permission, "permissions": []string{permission}}).AssertRedirect(roles)
		role := catalogID(t, admin, "admin_roles", "name", permission)
		user := client.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
			user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
		}))
		response := client.NewBrowser().ActingAs(&user).Get(path)
		if permission == "settings.read" {
			response.AssertForbidden()
		} else if permission == "products.import" {
			response.AssertOK().AssertInertia("Admin/Catalog/KoalaImports").AssertProp("adminPermissions", []string{"products.import", "products.read"})
		} else {
			response.AssertOK().AssertInertia("Admin/Catalog/KoalaImports").AssertProp("adminPermissions.1", permission)
		}
	}
}

func TestKoalaMySQLImportCrossesPagesAndReusesReceipts(t *testing.T) {
	settings := localKoalaFixture(t, "KOALA_TEST_FILE", "koala_reader")
	if settings["database"] != "koala_fixture" {
		t.Fatal("this test requires an isolated Koala database")
	}
	secret := settings["password"].(string)
	settings["revision"], settings["tls_mode"], settings["language_id"], settings["currency"] = 0, "disabled", 91, "EUR"
	env := laraveltest.Env(map[string]string{
		shopmodules.RootEnv: koalaModuleRoot(t),
		"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC), "SHOP_APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
	})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	queued := queuetest.New(admin)
	const setup = "/admin/settings/koala"
	const path = productsPath + "/import/koala"
	const history = productsPath + "/import/jobs"
	admin.Get(setup).AssertInertia("Admin/Settings/Koala").AssertProp("settings.configured", false)
	admin.PostJSON(path+"/brands", nil).AssertUnprocessable()
	admin.PutJSON(setup, settings).AssertRedirect(setup)
	ciphertext, err := db.Table("koala_source_settings").WhereEq("id", 1).Value[string](shop.Context(), "password_ciphertext")
	if err != nil || ciphertext == "" || strings.Contains(ciphertext, secret) {
		t.Fatal("la password Koala non è stata protetta")
	}
	admin.Get(setup).AssertProp("settings.configured", true).AssertPropMissing("settings.password").AssertDontSee(secret).AssertDontSee(ciphertext)
	admin.Get(path).AssertInertia("Admin/Catalog/KoalaImport").AssertProp("configured", true)
	settings["revision"], settings["language_id"], settings["password"] = 1, 3, ""
	admin.PutJSON(setup, settings).AssertRedirect(setup)
	admin.PostJSON(path+"/brands", nil).AssertUnprocessable()
	settings["revision"], settings["language_id"] = 2, 12
	admin.PutJSON(setup, settings).AssertRedirect(setup)
	brands := admin.PostJSON(path+"/brands", nil).AssertOK().AssertJSONPath("brands.0.name", "Altro marchio").
		AssertJSONPath("brands.3.name", "Marchio sorgente").AssertJSONPath("revision", 3)
	brandRevision := brands.JSON[struct {
		Revision int64 `json:"revision"`
	}]().Revision
	const localBrands = "/admin/catalog/references/brands"
	admin.PostJSON(localBrands, map[string]any{"name": "Marchio locale", "slug": "marchio-locale", "active": true}).AssertRedirectContains("/admin/catalog/references")
	localBrand := catalogID(t, admin, "catalog_brands", "name", "Marchio locale")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(admin.Context(), `INSERT INTO catalog_categories(id,name,slug) VALUES(701,'Felpe','felpe'),(702,'Sport','sport')`); err != nil {
		t.Fatal(err)
	}
	selection := map[string]any{"brand_id": 1, "category_ids": []int64{701, 702}, "target_brand_id": localBrand, "tax_class_id": taxClass, "source_price_mode": "exclusive", "source_revision": brandRevision}
	admin.PostJSON(path, selection).AssertRedirectContains(history + "/")
	admin.PostJSON(path, selection).AssertUnprocessable()
	first := catalogID(t, admin, "catalog_import_jobs", "source_label", "Koala · Marchio sorgente")
	queued.AssertPushed(func(job queuetest.Job[jobs.KoalaImport]) bool {
		return job.Job.JobID == first && job.Job.MediaSlot == 0 && job.Queue == "koala"
	})
	batch := fmt.Sprintf("%s/%d", history, first)
	admin.Get(batch).AssertProp("job.source_pending", true).AssertProp("job.state", "queued")
	read := func() {
		t.Helper()
		if err := koalaimport.Run(shop.Context()); err != nil {
			t.Fatal(err)
		}
	}
	importPage := func() {
		t.Helper()
		if err := catalogimport.Run(shop.Context()); err != nil {
			t.Fatal(err)
		}
	}
	importPage()
	admin.Get(batch).AssertProp("job.state", "queued")
	read()
	admin.Get(batch).AssertProp("totals.pending", 19).AssertProp("totals.failed", 1)
	rateID := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 22% · IT")
	rateURL := fmt.Sprintf("/admin/catalog/taxes/rates/%d", rateID)
	rate := map[string]any{"name": "IVA 22% · IT", "percentage": "23.00", "active": true}
	admin.PutJSON(rateURL, withFiscalRevision(t, admin, rate)).AssertRedirectContains("/admin/catalog/taxes")
	importPage()
	admin.Get(batch).AssertProp("job.state", "paused").AssertProp("job.pause_reason", "pricing").AssertProp("totals.pending", 19)
	admin.PutJSON(batch, map[string]any{"generation": 1, "paused": false}).AssertUnprocessable()
	rate["percentage"] = "22.00"
	admin.PutJSON(rateURL, withFiscalRevision(t, admin, rate)).AssertRedirectContains("/admin/catalog/taxes")
	admin.PutJSON(batch, map[string]any{"generation": 1, "paused": false}).AssertRedirect(batch)
	importPage()
	admin.Get(batch).AssertProp("job.state", "running").AssertProp("totals.imported", 19)
	admin.PutJSON(batch, map[string]any{"generation": 2, "paused": true}).AssertRedirect(batch)
	read()
	admin.Get(batch).AssertProp("job.state", "paused").AssertProp("totals.pending", 0)
	admin.PutJSON(batch, map[string]any{"generation": 3, "paused": false}).AssertRedirect(batch)
	read()
	importPage()
	admin.Get(batch).AssertProp("job.state", "completed").AssertProp("job.source_pending", false).
		AssertProp("totals.imported", 22).AssertProp("totals.failed", 1).AssertProp("totals.pending", 0)
	id := catalogID(t, admin, "catalog_products", "model", "K-SINGLE")
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": id, "category_id": 701})
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": id, "category_id": 702})
	admin.Get(path+"/languages").AssertOK().AssertJSONPath("languages.0.code", "fr-fr")
	textInput := map[string]any{"language": 3, "locale": "fr", "cursor": 0, "revision": 3}
	admin.PostJSON(path+"/texts", textInput).AssertOK().AssertJSONPath("updated", 1)
	admin.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": id, "locale": "fr", "name": "Veste"})
	admin.PostJSON(path+"/texts", textInput).AssertOK().AssertJSONPath("updated", 0)
	if _, err = db.Table("catalog_products_translations").WhereEq("entity_id", id).WhereEq("locale", "fr").Update(shop.Context(), db.Values{"name": "Locale"}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(path+"/texts", textInput).AssertOK().AssertJSONPath("updated", 0)
	admin.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": id, "locale": "fr", "name": "Locale"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": id, "name": "Giacca & dettagli", "status": "draft", "brand_id": localBrand, "minimum_quantity": 2, "packs": 3})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"product_id": id, "sku": "K-SINGLE", "price_cents": 610, "stock": 7, "active": true})
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"brand_id": localBrand, "code": "R1"})
	admin.AssertDatabaseHas("catalog_product_colors", db.Values{"product_id": id, "color_id": catalogID(t, admin, "catalog_brand_colors", "code", "R1")})
	admin.AssertDatabaseHas("catalog_products_translations", db.Values{"entity_id": id, "locale": "en", "name": "Jacket"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "K-3", "stock": 0})
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "K-OTHER"})
	body, err := db.Table("catalog_products").WhereEq("id", id).Value[string](shop.Context(), "description")
	if err != nil || !strings.Contains(body, "<td>50</td>") || strings.Contains(body, "source.example") || strings.Contains(body, "evil()") {
		t.Fatalf("descrizione importata: %q, %v", body, err)
	}
	admin.PostJSON(path, selection).AssertRedirectContains(history + "/")
	replay, err := db.Table("catalog_import_jobs").Where("id", ">", first).Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	// Fail the page commit after its lease was acquired in a separate transaction.
	if _, err := db.Exec(shop.Context(), "ALTER TABLE koala_import_requests ADD CONSTRAINT stop_page CHECK (cursor = 0) NOT VALID"); err != nil {
		t.Fatal(err)
	}
	attempt := jobs.KoalaImport{JobID: replay}
	shop.Attempt(attempt).AssertFailed()
	shop.AssertDatabaseHas("koala_import_requests", db.Values{"job_id": replay, "cursor": 0, "lease_token": nil, "lease_until": nil})
	if _, err := db.Exec(shop.Context(), "ALTER TABLE koala_import_requests DROP CONSTRAINT stop_page"); err != nil {
		t.Fatal(err)
	}
	shop.Attempt(attempt).AssertSucceeded()
	admin.Get(fmt.Sprintf("%s/%d", history, replay)).AssertProp("job.state", "completed").AssertProp("totals.skipped", 22).AssertProp("totals.failed", 1)
	admin.AssertDatabaseCount("catalog_products", 22).AssertDatabaseCount("catalog_import_receipts", 22)
}

func localKoalaFixture(t *testing.T, variable, user string) map[string]any {
	t.Helper()
	path := os.Getenv(variable)
	if path == "" {
		t.Skipf("requires the synthetic Koala fixture %s", variable)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(contents, &settings); err != nil {
		t.Fatal("invalid private fixture file")
	}
	secret, _ := settings["password"].(string)
	if settings["host"] != "127.0.0.1" || settings["username"] != user || secret == "" {
		t.Fatal("this test requires a local, read-only Koala fixture")
	}
	return settings
}

func koalaModuleRoot(t *testing.T) string {
	t.Helper()
	root := os.Getenv("KOALA_MODULE_TEST_ROOT")
	if root == "" {
		t.Fatal("set KOALA_MODULE_TEST_ROOT to the private registry of the running synthetic Koala module")
	}
	return root
}
