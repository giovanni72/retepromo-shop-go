package feature_test

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"
	"go.laravel.com/webtest"

	"app/bootstrap"
	"app/database/factories"
	"app/database/migrations"
	"app/support/media"
	"app/tests"
)

func TestHealthEndpointsRemainIndependentOfTheDatabase(t *testing.T) {
	shop := laraveltest.New(t, bootstrap.ShopOptions(), laraveltest.Env(map[string]string{
		"APP_ENV":           "testing",
		"APP_DEBUG":         "true",
		"DATABASE_URL":      "postgres://health:fixture@127.0.0.1:1/health?connect_timeout=1",
		"DB_WRITE_URL":      "",
		"DB_READ_URL":       "",
		"OTEL_SDK_DISABLED": "true",
	}))
	live := shop.Get("/health/live").AssertOK().AssertHeader("Cache-Control", "no-store").
		AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertHeaderMissing("Set-Cookie")
	ready := shop.Get("/health/ready").AssertStatus(http.StatusServiceUnavailable).
		AssertHeader("Cache-Control", "no-store").AssertHeader("X-Robots-Tag", "noindex, nofollow")
	if live.Body != "alive\n" || ready.Body != "not ready\n" {
		t.Fatalf("unexpected probe responses: live %q, ready %q", live.Body, ready.Body)
	}
	shop.Command("doctor").AssertExitCode(1).AssertOutputContains("Connessione al database non disponibile.")
}

func TestReadinessReportsPendingMigrationsWithoutApplyingThem(t *testing.T) {
	shop := tests.New(t)
	shop.Get("/health/ready").AssertOK()
	migration := migrations.All[len(migrations.All)-1].Name
	if _, err := db.Table("migrations").WhereEq("migration", migration).Delete(shop.Context()); err != nil {
		t.Fatal(err)
	}
	shop.Get("/health/live").AssertOK()
	shop.Get("/health/ready").AssertStatus(http.StatusServiceUnavailable).AssertDontSee(migration)
	shop.Command("doctor").AssertExitCode(1).AssertOutputContains("Migrazioni da applicare: 1.")
	shop.AssertDatabaseMissing("migrations", db.Values{"migration": migration})
}

func TestReadinessDetectsMissingCoreTableAndNewerSchema(t *testing.T) {
	t.Run("missing table", func(t *testing.T) {
		shop := tests.New(t)
		if _, err := db.Exec(shop.Context(), `ALTER TABLE customer_field_policy RENAME TO diagnostics_hidden_policy`); err != nil {
			t.Fatal(err)
		}
		shop.Get("/health/ready").AssertStatus(http.StatusServiceUnavailable).AssertDontSee("customer_field_policy")
		shop.Command("doctor").AssertExitCode(1).AssertOutputContains("Tabella essenziale mancante: customer_field_policy.")
	})
	t.Run("newer schema", func(t *testing.T) {
		shop := tests.New(t)
		if err := db.Table("migrations").Insert(shop.Context(), db.Values{"migration": "9999_future_migration", "batch": 2}); err != nil {
			t.Fatal(err)
		}
		shop.Get("/health/ready").AssertStatus(http.StatusServiceUnavailable).AssertDontSee("9999_future_migration")
		shop.Command("doctor").AssertExitCode(1).AssertOutputContains("Il database contiene migrazioni successive")
	})
}

func TestAdminDiagnosticsReportsCommerceCoverageAndMaintenance(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.FakeDisk(media.Disk))
	const diagnostics = "/admin/diagnostics"
	const methods = "/admin/catalog/checkout-methods"
	admin.Get(diagnostics).AssertRedirect("/admin/login")
	regular := admin.Create(factories.User)
	admin.NewBrowser().ActingAs(&regular).Get(diagnostics).AssertForbidden()
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner).TravelTo(time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC))
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT", "FR"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Corriere IT", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Contrassegno", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	admin.WithHeader("Accept", "application/json").Upload(mediaFilesPath, url.Values{"folder_id": {"1"}},
		webtest.FakeImage("image", "diagnostica.png", 80, 60)).AssertStatus(http.StatusCreated)
	file, err := media.Files.WhereEq("name", "diagnostica.png").First[media.File](admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin.Get(diagnostics).AssertOK().AssertHeader("Cache-Control", "no-store").AssertInertia("Admin/Diagnostics").
		AssertProp("report.checked_at", "2026-12-04T10:00:00Z").
		AssertProp("report.infrastructure.2.status", "ok").AssertPropMissing("report.infrastructure.2.storage_key").
		AssertProp("report.commerce.1.status", "attention").
		AssertProp("report.commerce.2.message", "Paesi abilitati senza un metodo configurato: FR.").
		AssertProp("report.commerce.3.status", "ok")
	if err := storage.Use(media.Disk).Delete(admin.Context(), file.Original()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(shop.Context(), db.Values{"maintenance_enabled": true}); err != nil {
		t.Fatal(err)
	}
	shop.Get("/").AssertStatus(http.StatusServiceUnavailable)
	shop.Get("/health/live").AssertOK()
	shop.Get("/health/ready").AssertOK()
	admin.TravelTo(time.Date(2026, 12, 4, 10, 5, 0, 0, time.UTC)).
		WithHeader("X-Inertia-Partial-Component", "Admin/Diagnostics").
		WithHeader("X-Inertia-Partial-Data", "report,storeRegional").
		Get(diagnostics).AssertInertia("Admin/Diagnostics").
		AssertProp("report.checked_at", "2026-12-04T10:05:00Z").
		AssertProp("report.infrastructure.2.status", "error").
		AssertProp("report.commerce.0.message", "La modalità manutenzione è attiva.")
}
