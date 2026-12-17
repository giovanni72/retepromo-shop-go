package feature_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/jobs"
	"app/models"
	"app/support/koalaimport"
	"app/tests"
)

const koalaTaxonomyPath = "/admin/catalog/references/import/koala"
const koalaHistory = productsPath + "/import/jobs"
const referencePath = "/admin/catalog/references"

func TestKoalaCategoriesAreAtomicAndPreserveLocalEdits(t *testing.T) {
	shop, admin := taxonomyClients(t)
	ctx := shop.Context()
	admin.Get(koalaTaxonomyPath).AssertInertia("Admin/Catalog/KoalaTaxonomy").AssertProp("configured", true)
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Solo categorie", "permissions": []string{"categories.write"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Solo categorie")
	user := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	operator := admin.NewBrowser().ActingAs(&user)
	operator.PostJSON(koalaTaxonomyPath, map[string]any{"kind": "brands", "source_revision": 1}).AssertForbidden()
	selection := map[string]any{"kind": "categories", "source_revision": 1}
	operator.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	id := catalogID(t, admin, "catalog_import_jobs", "kind", "categories")
	job := fmt.Sprintf("%s/%d", koalaHistory, id)
	operator.Get(job).AssertProp("job.state", "queued")
	key, err := db.Table("catalog_import_jobs").WhereEq("id", id).Value[string](ctx, "source")
	if err != nil || len(key) < 10 {
		t.Fatalf("identità sorgente non disponibile: %v", err)
	}
	conflictSlug := "felpe-" + strings.TrimPrefix(key, "k:")[:8] + "-11"
	admin.PostJSON(referencePath+"/categories", map[string]any{"name": "Categoria locale", "slug": conflictSlug}).AssertRedirect(referencePath)
	conflict := catalogID(t, admin, "catalog_categories", "slug", conflictSlug)
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	operator.Get(job).AssertProp("job.state", "completed").AssertProp("totals.failed", 1).
		AssertProp("items.data.0.problem", "L’indirizzo della categoria Koala 11 è già usato nel catalogo.")
	admin.AssertDatabaseCount("catalog_categories", 1).AssertDatabaseCount("koala_category_receipts", 0)
	admin.PutJSON(fmt.Sprintf("%s/categories/%d", referencePath, conflict), map[string]any{"name": "Categoria locale", "slug": "locale", "sort_order": 99}).AssertRedirect(referencePath)
	operator.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	id = newestTaxonomyJob(t, admin, "categories")
	job = fmt.Sprintf("%s/%d", koalaHistory, id)
	operator.PutJSON(job, map[string]any{"generation": 0, "paused": true}).AssertRedirect(job)
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	admin.AssertDatabaseCount("catalog_categories", 1)
	operator.PutJSON(job, map[string]any{"generation": 1, "paused": false}).AssertRedirect(job)
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	operator.Get(job).AssertProp("job.state", "completed").AssertProp("totals.imported", 3)
	admin.AssertDatabaseCount("catalog_categories", 4).AssertDatabaseCount("koala_category_receipts", 3)
	root, err := db.Table("koala_category_receipts").WhereEq("source_id", 90).Value[int64](ctx, "category_id")
	if err != nil {
		t.Fatal(err)
	}
	child := catalogID(t, admin, "catalog_categories", "name", "Felpe")
	admin.AssertDatabaseHas("catalog_categories", db.Values{"id": child, "parent_id": root, "description": "Per tutte le stagioni", "sort_order": 5, "active": false})
	admin.AssertDatabaseHas("catalog_categories_translations", db.Values{"entity_id": child, "locale": "en", "name": "Sweatshirts", "description": "For all seasons"})
	admin.Get(referencePath).AssertProp("entries.categories.1.id", child).AssertProp("entries.categories.1.parent_id", root).
		AssertProp("entries.categories.1.english.name", "Sweatshirts")
	shop.Get("/products").AssertProp("categories.0.name", "Abbigliamento & accessori")
	admin.PutJSON(fmt.Sprintf("%s/categories/%d", referencePath, root), map[string]any{"name": "Radice curata", "slug": "radice-curata", "active": true,
		"sort_order": 6, "description": "Descrizione locale", "english": map[string]any{"name": "Edited root", "description": "Local description"}}).AssertRedirect(referencePath)
	operator.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	operator.Get(fmt.Sprintf("%s/%d", koalaHistory, newestTaxonomyJob(t, admin, "categories"))).AssertProp("totals.skipped", 3)
	admin.AssertDatabaseHas("catalog_categories", db.Values{"id": root, "name": "Radice curata", "description": "Descrizione locale"})
	admin.AssertDatabaseHas("catalog_categories_translations", db.Values{"entity_id": root, "name": "Edited root"})
	admin.AssertDatabaseHas("catalog_categories", db.Values{"id": child, "parent_id": root})
}

func TestKoalaBrandsImportAndFillLogosWithoutOverwritingLocalBrand(t *testing.T) {
	ftp := localKoalaFixture(t, "KOALA_FTP_TEST_FILE", "koala_photos")
	shop, admin := taxonomyClients(t)
	ctx := shop.Context()
	ftp["revision"], ftp["tls_mode"], ftp["root_directory"], ftp["passive"], ftp["timeout_seconds"] = 0, "required", "/image", true, 6
	admin.PutJSON("/admin/settings/koala/ftp", ftp).AssertRedirect("/admin/settings/koala")
	admin.Get(koalaTaxonomyPath).AssertProp("logosAvailable", true)
	for _, data := range []map[string]any{
		{"name": "ALTRO MARCHIO", "slug": "altra-marca-locale", "logo_key": "/logo-locale.png", "description": "Testo locale", "active": false},
		{"name": "Doppione", "slug": "doppione-a"},
		{"name": "Seconda corrispondenza", "slug": "doppione-b", "english": map[string]any{"name": "Doppione"}},
	} {
		admin.PostJSON(referencePath+"/brands", data).AssertRedirect(referencePath)
	}
	selection := map[string]any{"kind": "brands", "source_revision": 1, "import_logos": true}
	admin.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	job := newestTaxonomyJob(t, admin, "brands")
	admin.Get(fmt.Sprintf("%s/%d", koalaHistory, job)).AssertProp("totals.imported", 2).
		AssertProp("mediaTotals.pending", 2)
	if err := koalaimport.RunMedia(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(fmt.Sprintf("%s/%d", koalaHistory, job)).AssertProp("job.state", "completed").AssertProp("totals.imported", 2).
		AssertProp("totals.skipped", 1).AssertProp("totals.failed", 1).AssertProp("mediaTotals.failed", 1)
	admin.AssertDatabaseCount("catalog_brands", 5).AssertDatabaseCount("media_files", 1).AssertDatabaseCount("koala_brand_receipts", 3)
	admin.AssertDatabaseHas("catalog_brands", db.Values{"name": "ALTRO MARCHIO", "logo_key": "/logo-locale.png", "description": "Testo locale", "active": false})
	admin.AssertDatabaseHas("catalog_import_items", db.Values{"job_id": job, "source_id": "3", "state": "failed", "problem": "Più marchi locali corrispondono al nome Koala."})
	brand := catalogID(t, admin, "catalog_brands", "name", "Marchio sorgente")
	fileID := catalogID(t, admin, "media_files", "name", "marchio.png")
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": brand, "logo_media_id": fileID})
	admin.AssertDatabaseHas("catalog_brands_translations", db.Values{"entity_id": brand, "name": "Marchio sorgente"})
	red := catalogID(t, admin, "catalog_option_values", "name", "Rosso")
	admin.AssertDatabaseHas("catalog_brand_colors", db.Values{"value_id": red, "brand_id": brand, "code": "R1"}).
		AssertDatabaseCount("catalog_brand_colors", 1)
	admin.AssertDatabaseHas("catalog_brands", db.Values{"name": "Marchio guasto", "logo_media_id": nil})
	slug, err := db.Table("catalog_brands").WhereEq("id", brand).Value[string](ctx, "slug")
	if err != nil {
		t.Fatal(err)
	}
	logoPath := fmt.Sprintf("/catalog-media/%d/thumbnail", fileID)
	shop.Get("/products?brand="+slug).AssertProp("selectedBrand.name", "Marchio sorgente").AssertProp("selectedBrand.logo", logoPath)
	product := catalogProductData("logo-koala-demo", "KOALA-LOGO-DEMO")
	product["status"], product["brand_id"], product["tax_class_id"] = "published", brand,
		catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	shop.Get("/products/logo-koala-demo").AssertInertia("Shop/Products/Show").AssertProp("brand.slug", slug).AssertProp("brand.logo", logoPath)
	shop.Get(logoPath).AssertOK().AssertHeader("Content-Type", "image/png")
	admin.DeleteJSON(fmt.Sprintf("%s/%d", mediaFilesPath, fileID), nil).AssertUnprocessable()
	brandPath := fmt.Sprintf("%s/brands/%d", referencePath, brand)
	update := map[string]any{"name": "Marchio rinominato", "slug": slug, "active": false, "description": "Testo scelto", "logo_key": fmt.Sprintf("media:%d", fileID)}
	admin.PutJSON(brandPath, update).AssertRedirect(referencePath)
	shop.Get(logoPath).AssertNotFound()
	admin.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	if err := koalaimport.RunMedia(ctx); err != nil {
		t.Fatal(err)
	}
	admin.Get(fmt.Sprintf("%s/%d", koalaHistory, newestTaxonomyJob(t, admin, "brands"))).AssertProp("totals.skipped", 3).AssertProp("job.state", "completed")
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": brand, "logo_media_id": fileID, "name": "Marchio rinominato", "description": "Testo scelto"})
	admin.AssertDatabaseCount("media_files", 1)
	update["logo_key"], update["active"] = "", true
	admin.PutJSON(brandPath, update).AssertRedirect(referencePath)
	admin.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	if err := koalaimport.RunTaxonomy(ctx); err != nil {
		t.Fatal(err)
	}
	if err := koalaimport.RunMedia(ctx); err != nil {
		t.Fatal(err)
	}
	admin.AssertDatabaseHas("catalog_brands", db.Values{"id": brand, "logo_media_id": fileID, "name": "Marchio rinominato"})
	admin.AssertDatabaseCount("media_files", 1)
}

func taxonomyClients(t *testing.T) (*laraveltest.Client, *laraveltest.Client) {
	t.Helper()
	mysql := localKoalaFixture(t, "KOALA_TEST_FILE", "koala_reader")
	if mysql["database"] != "koala_fixture" {
		t.Fatal("this test requires an isolated Koala database")
	}
	mysql["revision"], mysql["tls_mode"], mysql["language_id"], mysql["currency"] = 0, "disabled", 91, "EUR"
	env := laraveltest.Env(map[string]string{shopmodules.RootEnv: koalaModuleRoot(t), "APP_KEY": crypt.GenerateKey(crypt.AES256CBC),
		"SHOP_APP_KEY": crypt.GenerateKey(crypt.AES256CBC), "CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, env)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	queuetest.New(admin)
	admin.PutJSON("/admin/settings/koala", mysql).AssertRedirect("/admin/settings/koala")
	return shop, admin
}

func newestTaxonomyJob(t *testing.T, client *laraveltest.Client, kind string) int64 {
	t.Helper()
	id, err := db.Table("catalog_import_jobs").WhereEq("kind", kind).OrderByDesc("id").Value[int64](client.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestKoalaCannotResumeWhileAnotherLotIsActive(t *testing.T) {
	_, admin := taxonomyClients(t)
	selection := map[string]any{"kind": "brands", "source_revision": 1}
	admin.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	first := fmt.Sprintf("%s/%d", koalaHistory, newestTaxonomyJob(t, admin, "brands"))
	admin.PutJSON(first, map[string]any{"generation": 0, "paused": true}).AssertRedirect(first)
	admin.PostJSON(koalaTaxonomyPath, selection).AssertRedirectContains(koalaHistory + "/")
	admin.PutJSON(first, map[string]any{"generation": 1, "paused": false}).AssertUnprocessable().
		AssertJSONPath("errors.generation.0", "Esiste già un lotto attivo per questa importazione Koala.")
	admin.Get(first).AssertProp("job.state", "paused")
}

func TestKoalaTaxonomyCanRetryAfterRolledBackWrite(t *testing.T) {
	shop, admin := taxonomyClients(t)
	admin.PostJSON(koalaTaxonomyPath, map[string]any{"kind": "categories", "source_revision": 1}).AssertRedirectContains(koalaHistory + "/")
	id := newestTaxonomyJob(t, admin, "categories")
	ctx := shop.Context()
	if _, err := db.Exec(ctx, "ALTER TABLE catalog_import_jobs ADD CONSTRAINT stop_taxonomy CHECK (state = 'queued') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	attempt := jobs.KoalaImport{JobID: id}
	shop.Attempt(attempt).AssertFailed()
	shop.AssertDatabaseHas("koala_taxonomy_imports", db.Values{"job_id": id, "lease_token": nil, "lease_until": nil})
	if _, err := db.Exec(ctx, "ALTER TABLE catalog_import_jobs DROP CONSTRAINT stop_taxonomy"); err != nil {
		t.Fatal(err)
	}
	shop.Attempt(attempt).AssertSucceeded()
	shop.AssertDatabaseHas("catalog_import_jobs", db.Values{"id": id, "state": "completed"})
}

func TestKoalaFailedAttemptPreservesReplacementLease(t *testing.T) {
	shop, admin := taxonomyClients(t)
	admin.PostJSON(koalaTaxonomyPath, map[string]any{"kind": "categories", "source_revision": 1}).AssertRedirectContains(koalaHistory + "/")
	id := newestTaxonomyJob(t, admin, "categories")
	ctx := shop.Context()
	if _, err := db.Exec(ctx, "ALTER TABLE catalog_import_jobs ADD CONSTRAINT stop_taxonomy CHECK (state = 'queued') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	// Client.Context finishes in test cleanup. Register the check before creating
	// that scope so it runs after the old attempt's finish callback.
	row := db.Table("koala_taxonomy_imports").WhereEq("job_id", id)
	t.Cleanup(func() {
		token, err := row.Value[string](context.WithoutCancel(ctx), "lease_token")
		if err != nil || token != "replacement" {
			t.Errorf("replacement lease lost: %v", err)
		}
	})
	if err := koalaimport.RunTaxonomy(shop.Context()); err == nil {
		t.Fatal("expected a rolled back taxonomy write")
	}
	changed, err := row.WhereNotNull("lease_token").Update(ctx, db.Values{"lease_token": "replacement"})
	if err != nil || changed != 1 {
		t.Fatalf("replace lease: %d, %v", changed, err)
	}
}
