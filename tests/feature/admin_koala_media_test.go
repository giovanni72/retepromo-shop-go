package feature_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"app/bootstrap"
	"app/database/factories"
	"app/internal/mediaquota"
	"app/internal/shopmodules"
	"app/jobs"
	"app/models"
	"app/services"
	"app/support/catalogimport"
	"app/support/koalaimport"
	"app/tests"
)

func TestKoalaFTPSImportsImagesAndResumesAfterTransferFailure(t *testing.T) {
	mysql := localKoalaFixture(t, "KOALA_TEST_FILE", "koala_reader")
	if mysql["database"] != "koala_fixture" {
		t.Fatal("this test requires an isolated Koala database")
	}
	ftp := localKoalaFixture(t, "KOALA_FTP_TEST_FILE", "koala_photos")
	secret := ftp["password"].(string)
	mysql["revision"], mysql["tls_mode"], mysql["language_id"], mysql["currency"] = 0, "disabled", 91, "EUR"
	ftp["revision"], ftp["tls_mode"], ftp["root_directory"], ftp["passive"], ftp["timeout_seconds"] = 0, "required", "/image/", true, 6
	ftp["password"] = "intentionally-incorrect"
	root := filepath.Join(t.TempDir(), "media")
	env := laraveltest.Env(map[string]string{
		shopmodules.RootEnv: koalaModuleRoot(t),
		"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC), "SHOP_APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"CATALOG_MEDIA_ROOT": root,
	})
	shop := tests.New(t, env, koalaQueueEnv())
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	queuetest.New(admin)
	const setup = "/admin/settings/koala"
	const path = productsPath + "/import/koala"
	const history = productsPath + "/import/jobs"
	admin.PutJSON(setup, mysql).AssertRedirect(setup)
	admin.Get(setup).AssertProp("ftp.configured", false).AssertProp("ftp.tls_mode", "required")
	admin.Get(path).AssertProp("imagesAvailable", false)
	admin.PutJSON(setup+"/ftp", ftp).AssertRedirect(setup)
	admin.Get(setup).AssertProp("ftp.configured", true).AssertProp("ftp.root_directory", "/image").AssertPropMissing("ftp.password").AssertDontSee("intentionally-incorrect")
	admin.Get(path).AssertProp("imagesAvailable", true)
	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Destinazione Foto", "slug": "destinazione-foto", "active": true}).AssertRedirectContains("/admin/catalog/references")
	localBrand := catalogID(t, admin, "catalog_brands", "name", "Destinazione Foto")
	taxClass := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	selection := map[string]any{"brand_id": 2, "target_brand_id": localBrand, "tax_class_id": taxClass, "source_price_mode": "exclusive", "source_revision": 1, "import_images": true}
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Solo catalogo", "permissions": []string{"products.import"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Solo catalogo")
	limited := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	operator := admin.NewBrowser().ActingAs(&limited)
	operator.Get(path).AssertProp("imagesAvailable", false)
	operator.PostJSON(path, selection).AssertUnprocessable().AssertJSONPath("errors.import_images.0", "Serve il permesso di modifica della libreria immagini.")
	ctx := shop.Context()
	loadProducts := func() {
		t.Helper()
		if err := koalaimport.Run(ctx); err != nil {
			t.Fatal(err)
		}
		if err := catalogimport.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	selection["import_images"] = false
	admin.PostJSON(path, selection).AssertRedirectContains(history + "/")
	loadProducts()
	admin.AssertDatabaseCount("catalog_products", 4).AssertDatabaseCount("media_files", 0)

	selection["import_images"] = true
	admin.PostJSON(path, selection).AssertRedirectContains(history + "/")
	job := newestTaxonomyJob(t, admin, "products")
	batch := fmt.Sprintf("%s/%d", history, job)
	loadProducts()
	admin.Get(batch).AssertProp("totals.skipped", 4).AssertProp("mediaTotals.pending", 4)
	drainMedia := func(jobID int64) {
		t.Helper()
		for range 10 {
			worked, err := koalaimport.AdvanceMedia(ctx, jobID)
			if err != nil {
				t.Fatal(err)
			}
			if !worked {
				return
			}
		}
		t.Fatal("le lavorazioni disponibili non sono terminate")
	}
	drainMedia(job)
	admin.Get(batch).AssertProp("job.state", "running").AssertProp("mediaTotals.pending", 3).
		AssertProp("mediaTotals.failed", 1).AssertProp("totals.skipped", 4)
	admin.AssertDatabaseCount("media_files", 0)
	ftp["revision"], ftp["password"] = 1, secret
	admin.PutJSON(setup+"/ftp", ftp).AssertRedirect(setup)
	ciphertext, err := db.Table("koala_ftp_settings").WhereEq("id", 1).Value[string](ctx, "password_ciphertext")
	if err != nil || ciphertext == "" || strings.Contains(ciphertext, secret) {
		t.Fatal("the FTPS credentials were not protected")
	}
	admin.Get(setup).AssertPropMissing("ftp.password_ciphertext").AssertDontSee(ciphertext).AssertDontSee(secret)
	defer shop.TravelBack()
	shop.Travel(11 * time.Second)
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := mediaquota.Init(ctx, root, 1); err != nil {
		t.Fatal(err)
	}
	services.From(ctx).ManagedShopID = "tenant"
	pad := filepath.Join(root, "quota-fixture")
	if err := os.WriteFile(pad, make([]byte, mediaquota.MiB), 0600); err != nil {
		t.Fatal(err)
	}
	drainMedia(job)
	admin.Get(batch).AssertProp("job.state", "completed").AssertProp("mediaTotals.failed", 4)
	admin.AssertDatabaseCount("media_files", 0).AssertDatabaseHas("koala_import_media", db.Values{"job_id": job, "state": "failed", "problem": mediaquota.ErrFull.Error()})
	if err := os.Remove(pad); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(path, selection).AssertRedirectContains(history + "/")
	job = newestTaxonomyJob(t, admin, "products")
	batch = fmt.Sprintf("%s/%d", history, job)
	loadProducts()
	drainMedia(job)
	admin.Get(batch).AssertProp("job.state", "completed").AssertProp("totals.skipped", 4).
		AssertProp("mediaTotals.completed", 1).AssertProp("mediaTotals.warning", 1).AssertProp("mediaTotals.failed", 2)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "K-BAD-IMAGE", "media_id": nil})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "K-UNSAFE-PATH", "media_id": nil})
	admin.AssertDatabaseCount("media_files", 3).AssertDatabaseCount("koala_media_receipts", 3)
	main := catalogID(t, admin, "media_files", "name", "front.png")
	alt := catalogID(t, admin, "media_files", "name", "alternate #1.png")
	red := catalogID(t, admin, "media_files", "name", "rosso.png")
	product := catalogID(t, admin, "catalog_products", "model", "K-OTHER")
	folder := catalogID(t, admin, "media_folders", "name", "destinazione-foto")
	admin.AssertDatabaseHas("media_folders", db.Values{"parent_id": folder, "name": "base"})
	admin.AssertDatabaseHas("media_folders", db.Values{"parent_id": folder, "name": "variants"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"id": product, "media_id": main, "status": "draft"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "K-SHARED", "media_id": main})
	admin.AssertDatabaseCount("catalog_product_images", 1).AssertDatabaseHas("catalog_product_images", db.Values{"product_id": product, "media_id": alt})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"product_id": product, "sku": "K-OTHER", "media_id": red})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"product_id": product, "sku": "K-OTHER-BLU", "media_id": nil})
	admin.Get(fmt.Sprintf("%s/%d/preview", mediaFilesPath, red)).AssertOK().AssertHeader("Content-Type", "image/png")
	admin.DeleteJSON(fmt.Sprintf("%s/%d", mediaFilesPath, main), nil).AssertUnprocessable()
	original := func(id int64) string { return fmt.Sprintf("/catalog-media/%d/original", id) }
	shop.Get(original(main)).AssertNotFound()
	slug, err := db.Table("catalog_products").WhereEq("id", product).Value[string](ctx, "slug")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(ctx, db.Values{"status": "published"}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/products/"+slug).AssertInertia("Shop/Products/Show").AssertProp("product.image", original(main)).
		AssertProp("gallery.0", original(alt)).AssertProp("variants.0.image", original(red)).AssertProp("variants.1.image", "")
	for _, id := range []int64{main, alt, red} {
		shop.Get(original(id)).AssertOK().AssertHeader("Content-Type", "image/png")
	}
	// Replay through the shared shop queue, including both independent media slots.
	bootstrap.BindKoalaQueue(admin.Context(), ctx)
	admin.PostJSON(path, selection).AssertRedirectContains(history + "/")
	replay := newestTaxonomyJob(t, admin, "products")
	shop.AssertDatabaseCount("jobs", 1)
	options := bootstrap.QueueWorkerOptions()
	options.DB = db.From(ctx)
	worker := laraveltest.New(t, options, env, koalaQueueEnv()).TravelTo(shop.Now())
	worker.Command("queue:work --queue=koala --max-jobs=1 --stop-when-empty").AssertSuccessful()
	shop.AssertDatabaseCount("jobs", 2)
	if _, err := db.Exec(ctx, "ALTER TABLE koala_import_media ADD CONSTRAINT stop_media CHECK (state = 'pending') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	worker.Attempt(jobs.KoalaImport{JobID: replay, MediaSlot: 1}).AssertFailed()
	shop.AssertDatabaseHas("koala_import_media", db.Values{"job_id": replay, "attempts": 1, "state": "pending", "lease_token": nil, "lease_until": nil})
	if _, err := db.Exec(ctx, "ALTER TABLE koala_import_media DROP CONSTRAINT stop_media"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		worker.Travel(time.Second).Command("queue:work --queue=koala --stop-when-empty").AssertSuccessful()
	}
	shop.AssertDatabaseCount("jobs", 0).AssertDatabaseCount("failed_jobs", 0)
	admin.Get(fmt.Sprintf("%s/%d", history, replay)).AssertProp("job.state", "completed").AssertProp("totals.skipped", 4)
	admin.AssertDatabaseCount("media_files", 3).AssertDatabaseCount("catalog_import_receipts", 4)
}
