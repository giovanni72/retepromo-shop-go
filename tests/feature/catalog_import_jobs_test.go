package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalogimport"
	"app/support/fiscal"
	"app/support/media"
	"app/tests"
)

func TestCatalogSourceImportResumesAndDeduplicatesUsingSourceReceipts(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const source = "koala-demo"
	const base = productsPath + "/import"
	admin.Get(base+"/jobs").AssertInertia("Admin/Catalog/ImportJobs").AssertProp("jobs.total", 0)
	admin.PostJSON("/admin/catalog/options", map[string]any{"name": "Colore", "values": []string{"Rosso"}}).AssertRedirect("/admin/catalog/options")
	option := catalogID(t, admin, "catalog_options", "name", "Colore")
	value := catalogID(t, admin, "catalog_option_values", "name", "Rosso")
	first := sourcedProduct("1001", "lotto-a")
	first["option_ids"] = []int64{option}
	first["variants"] = []map[string]any{{"sku": "lotto-a-red", "price": "12,20", "stock": 7, "active": true, "value_ids": []int64{value}}}
	invalid := sourcedProduct("1004", "lotto-d")
	invalid["price"] = "non valido"
	rows := []map[string]any{first, sourcedProduct("1002", "lotto-b"), sourcedProduct("1003", "lotto-c"), invalid}
	for i := range 20 {
		rows = append(rows, sourcedProduct(fmt.Sprintf("extra-%d", i), fmt.Sprintf("lotto-extra-%d", i)))
	}
	request := previewSourceImport(t, admin, source, rows)
	admin.PostJSON(base, map[string]any{"payload": request["payload"], "import_token": request["import_token"], "source": "altra-sorgente"}).
		AssertUnprocessable()
	admin.PostJSON(base, request).AssertRedirectContains(base + "/jobs/")
	jobID := catalogID(t, admin, "catalog_import_jobs", "source", source)
	path := fmt.Sprintf("%s/jobs/%d", base, jobID)
	admin.PostJSON(base, request).AssertRedirect(path)
	admin.AssertDatabaseCount("catalog_import_jobs", 1).AssertDatabaseCount("catalog_products", 0)
	admin.Get(path).AssertInertia("Admin/Catalog/ImportJob").AssertProp("job.state", "queued").
		AssertProp("totals.pending", 23).AssertProp("totals.failed", 1).AssertPropMissing("items.data.0.payload")
	local := catalogProductData("prodotto-locale", "LOTTO-B")
	local["name"] = "Prodotto locale"
	admin.WithoutRedirects().PostJSON(productsPath, local).AssertStatus(302)

	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "running").AssertProp("totals.imported", 19).
		AssertProp("totals.failed", 2).AssertProp("totals.pending", 3)
	admin.PutJSON(path, map[string]any{"generation": 0, "paused": true}).AssertRedirect(path)
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "paused").AssertProp("totals.pending", 3)
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertRedirect(path)
	admin.PutJSON(path, map[string]any{"generation": 0, "paused": true}).AssertUnprocessable()
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "completed").AssertProp("totals.imported", 22).
		AssertProp("totals.failed", 2).AssertProp("totals.pending", 0)
	aID := catalogID(t, admin, "catalog_products", "model", "LOTTO-A")
	admin.AssertDatabaseHas("operation_events", db.Values{
		"resource": "catalog_products", "resource_key": strconv.FormatInt(aID, 10), "action": "INSERT", "administrator_id": owner.ID,
	})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"product_id": aID, "sku": "LOTTO-A-RED", "stock": 7, "price_cents": 1220})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "LOTTO-C", "name": "Nome condiviso", "status": "draft"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "LOTTO-B", "name": "Prodotto locale"})
	admin.AssertDatabaseHas("catalog_import_receipts", db.Values{"source": source, "source_id": "1001", "product_id": aID})
	admin.AssertDatabaseMissing("catalog_import_receipts", db.Values{"source": source, "source_id": "1002"})

	changedSource := sourcedProduct("1001", "in-arrivo-da-sorgente")
	replay := previewSourceImport(t, admin, source, []map[string]any{changedSource})
	admin.PostJSON(base, replay).AssertRedirectContains(base + "/jobs/")
	admin.Get(base+"/jobs").AssertProp("jobs.total", 2)
	admin.AssertDatabaseHas("catalog_import_items", db.Values{"source_id": "1001", "state": "skipped", "product_id": aID})
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "IN-ARRIVO-DA-SORGENTE"})
	admin.PostJSON(base+"/preview", map[string]any{"source": source, "payload": `[{"source_id":"same"},{"source_id":"same"}]`}).
		AssertUnprocessable()
}

func TestCatalogSourceImportRechecksPermissionsAndPriceConvention(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const roles = "/admin/settings/roles"
	role := map[string]any{"name": "Operatore importazioni", "permissions": []string{"products.import"}}
	admin.PostJSON(roles, role).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", "Operatore importazioni")
	account := func() models.User {
		return admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
			user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
		}))
	}
	owner, other := account(), account()
	operator := admin.NewBrowser().ActingAs(&owner)
	const base = productsPath + "/import"
	request := previewSourceImport(t, operator, "sorgente-lavoro", []map[string]any{sourcedProduct("01", "permessi-import")})
	operator.PostJSON(base, request).AssertRedirectContains(base + "/jobs/")
	id := catalogID(t, admin, "catalog_import_jobs", "source", "sorgente-lavoro")
	path := fmt.Sprintf("%s/jobs/%d", base, id)
	admin.Get(path).AssertOK()
	outsider := admin.NewBrowser().ActingAs(&other)
	outsider.Get(path).AssertNotFound()
	outsider.PutJSON(path, map[string]any{"generation": 0, "paused": true}).AssertNotFound()

	const adminUsers = "/admin/settings/administrators"
	userPath := fmt.Sprintf("%s/%d", adminUsers, owner.ID)
	admin.PutJSON(userPath, map[string]any{"revision": 0, "role_id": roleID, "active": false}).AssertRedirect(adminUsers)
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "paused").AssertProp("job.pause_reason", "permission").AssertProp("totals.pending", 1)
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "PERMESSI-IMPORT"})
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertUnprocessable()
	admin.PutJSON(userPath, map[string]any{"revision": 1, "role_id": roleID, "active": true}).AssertRedirect(adminUsers)
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertRedirect(path)

	original, err := fiscal.Load(admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	newMode := fiscal.Exclusive
	if original.PriceMode == newMode {
		newMode = fiscal.Inclusive
	}
	if _, err := fiscal.SettingsTable.WhereEq("id", 1).Update(admin.Context(), db.Values{"price_mode": newMode}); err != nil {
		t.Fatal(err)
	}
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "paused").AssertProp("job.pause_reason", "pricing").AssertProp("totals.pending", 1)
	admin.PutJSON(path, map[string]any{"generation": 3, "paused": false}).AssertUnprocessable()
	if _, err := fiscal.SettingsTable.WhereEq("id", 1).Update(admin.Context(), db.Values{"price_mode": original.PriceMode}); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(path, map[string]any{"generation": 3, "paused": false}).AssertRedirect(path)
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "completed").AssertProp("totals.imported", 1)
}

func TestCatalogImportRechecksLibraryAccessBeforeAttachingImages(t *testing.T) {
	admin := tests.NewAdmin(t, laraveltest.FakeDisk(media.Disk))
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	file := admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, nil,
		webtest.FakeImage("image", "catalogo-import.png", 32, 32)).AssertStatus(201).JSON[media.File]()
	const roles = "/admin/settings/roles"
	name := "Importazione con foto"
	admin.PostJSON(roles, map[string]any{"name": name, "permissions": []string{"products.import", "media.read"}}).AssertRedirect(roles)
	roleID := catalogID(t, admin, "admin_roles", "name", name)
	user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	operator := admin.NewBrowser()
	operator.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	entry := sourcedProduct("1", "importazione-con-foto")
	entry["image_key"] = fmt.Sprintf("media:%d", file.ID)
	const base = productsPath + "/import"
	const source = "catalogo-con-foto"
	request := previewSourceImport(t, operator, source, []map[string]any{entry})
	operator.PostJSON(base, request).AssertRedirectContains(base + "/jobs/")
	job := catalogID(t, admin, "catalog_import_jobs", "source", source)
	path := fmt.Sprintf("%s/jobs/%d", base, job)

	rolePath := fmt.Sprintf("%s/%d", roles, roleID)
	admin.PutJSON(rolePath, map[string]any{"revision": 0, "name": name, "permissions": []string{"products.import"}}).AssertRedirect(roles)
	staleContext := auth.WithUser(admin.Context(), &user)
	err := db.Transaction(staleContext, func(ctx context.Context) error {
		_, err := adminaccess.CheckActor(ctx, adminaccess.ProductsImport)
		return err
	})
	var denied *auth.Denial
	if !errors.As(err, &denied) {
		t.Fatalf("sessione superata: atteso rifiuto del salvataggio, ottenuto %v", err)
	}
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "paused").AssertProp("job.pause_reason", "permission").AssertProp("totals.pending", 1)
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "IMPORTAZIONE-CON-FOTO"})
	preview := map[string]any{"source": source, "payload": request["payload"]}
	operator.PostJSON(base+"/preview", preview).AssertUnauthorized()
	operator.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	operator.PostJSON(base+"/preview", preview).AssertForbidden()
	admin.PutJSON(rolePath, map[string]any{"revision": 1, "name": name, "permissions": []string{"products.import", "media.read"}}).AssertRedirect(roles)
	admin.PutJSON(path, map[string]any{"generation": 1, "paused": false}).AssertRedirect(path)
	if err := catalogimport.Run(admin.Context()); err != nil {
		t.Fatal(err)
	}
	admin.Get(path).AssertProp("job.state", "completed").AssertProp("totals.imported", 1)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "IMPORTAZIONE-CON-FOTO", "media_id": file.ID})
}

func sourcedProduct(id, code string) map[string]any {
	return map[string]any{"source_id": id, "name": "Nome condiviso", "model": code, "slug": code,
		"price": "10", "stock": 1, "minimum_quantity": 1, "packs": 1}
}

func previewSourceImport(t *testing.T, client *laraveltest.Client, source string, rows []map[string]any) map[string]any {
	t.Helper()
	payload, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"source": source, "payload": string(payload)}
	result := client.PostJSON(productsPath+"/import/preview", input).AssertOK()
	token := result.JSON[struct {
		Token string `json:"token"`
	}]().Token
	if token == "" {
		t.Fatal("anteprima senza token")
	}
	input["import_token"] = token
	return input
}
