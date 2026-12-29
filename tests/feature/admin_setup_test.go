package feature_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/support/adminsetup"
	"app/tests"
)

const setupURL = "/admin/setup"
const setupEmail = "proprietario@example.test"
const setupPassword = "A-password-for-the-first-owner"

func TestInitialSetupCreatesOwnerAndSetsStoreLanguages(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	shop.Get("/setup").AssertRedirect(setupURL).AssertHeader("Cache-Control", "no-store")
	admin.Get(setupURL).AssertRedirect("/admin/login")
	admin.Post(setupURL, setupValues(strings.Repeat("x", adminsetup.CodeLength))).AssertStatus(http.StatusConflict)

	code := setupCode(t, admin)
	admin.Get("/admin/login").AssertRedirect(setupURL)
	admin.Post("/admin/language", url.Values{"target": {"setup"}, "locale": {"en"}}).AssertRedirect(setupURL)
	admin.Get(setupURL).AssertInertia("Admin/Setup").AssertProp("canInstallDemo", true).AssertProp("adminLocale", "en").
		AssertHeader("Cache-Control", "no-store").AssertDontSee(code)

	form := setupValues(strings.Repeat("x", adminsetup.CodeLength))
	admin.From(setupURL).Post(setupURL, form).AssertRedirectBackWithErrors("token").
		AssertSessionMissingInput("token").AssertSessionMissingInput("password")
	form.Set("token", code)
	form.Del("english")
	admin.From(setupURL).WithoutRedirects().Post(setupURL, form).AssertRedirect(setupURL)
	admin.Get(setupURL).AssertProp("ownerEmail", strings.ToUpper(setupEmail)).AssertProp("storeName", "Negozio iniziale").
		AssertProp("languages.english", false).AssertProp("languages.primary", "en").
		AssertProp("errors.primary", "Choose one of the enabled languages as the primary language.").
		AssertPropMissing("token").AssertPropMissing("password")
	admin.AssertDatabaseCount("users", 0)

	form.Set("english", "on")
	form.Del("italian")
	admin.From(setupURL).Post(setupURL, form).AssertRedirect("/admin/login").AssertGuest()
	admin.AssertDatabaseHas("users", db.Values{"is_admin": true, "admin_active": true, "email": setupEmail, "admin_locale": "en"})
	admin.AssertDatabaseMissing("users", db.Values{"email": setupEmail, "password": setupPassword})
	admin.AssertDatabaseHas("admin_setup", db.Values{"completed": true, "token_digest": nil, "expires_at": nil})
	admin.AssertDatabaseCount("catalog_products", 0)
	shop.Get("/").AssertOK().AssertHeader("Content-Language", "en").AssertProp("name", "Negozio iniziale")
	admin.Post(setupURL, form).AssertStatus(http.StatusConflict)
	admin.Get(setupURL).AssertRedirect("/admin/login")
	if _, err := adminsetup.IssueCode(admin.Context()); !errors.Is(err, adminsetup.ErrClosed) {
		t.Fatalf("setup code was offered after completion: %v", err)
	}

	admin.From("/admin/login").Post("/admin/login", url.Values{"email": {setupEmail}, "password": {setupPassword}}).
		AssertRedirect("/admin").AssertAuthenticated()
	admin.Get("/admin").AssertInertia("Admin/Dashboard").AssertProp("admin.owner", true)
}

func TestInitialSetupCodeRotationExpiryAndConsoleCreation(t *testing.T) {
	client := tests.NewAdmin(t)
	first := setupCode(t, client)
	second := setupCode(t, client)
	client.From(setupURL).Post(setupURL, setupValues(first)).AssertRedirectBackWithErrors("token")
	client.Travel(adminsetup.ValidFor)
	client.Get(setupURL).AssertRedirect("/admin/login")
	client.Post(setupURL, setupValues(second)).AssertStatus(http.StatusConflict)
	client.AssertDatabaseCount("users", 0)
	third := setupCode(t, client)

	client.Command("admin:create",
		laraveltest.Answer("Nome", "Amministratore"),
		laraveltest.Answer("Email", "console@example.test"),
		laraveltest.Answer("Password (almeno 12 caratteri)", setupPassword),
		laraveltest.Answer("Conferma password", setupPassword),
	).AssertSuccessful()
	client.Post(setupURL, setupValues(third)).AssertStatus(http.StatusConflict)
	client.AssertDatabaseCount("store_page_roles", 5)
	client.AssertDatabaseHas("admin_setup", db.Values{"completed": true, "token_digest": nil})
	client.AssertDatabaseCount("users", 1)
}

func TestInitialSetupInstallsOptionalDemoWithPublicVariantImages(t *testing.T) {
	disk := laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": t.TempDir()})
	shop := tests.New(t, disk)
	admin := tests.AdminOnSharedDatabase(t, shop, disk)

	form := setupValues(setupCode(t, admin))
	form.Set("primary", "it")
	form.Set("demo", "on")
	admin.From(setupURL).Post(setupURL, form).AssertRedirect("/admin/login")
	admin.AssertDatabaseCount("catalog_products", 8)
	admin.AssertDatabaseCount("catalog_variants", 4)
	admin.AssertDatabaseCount("media_files", 6)

	blue, err := db.Table("media_files").WhereEq("name", "shirt-blue.png").Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	photo := fmt.Sprintf("/catalog-media/%d/original", blue)
	shop.Get("/en/products/demo-tshirt-atelier").AssertOK().AssertProp("product.name", "Atelier T-shirt").
		AssertProp("variants.0.sku", "DEMO-SHIRT-BLUE-M").
		AssertProp("variants.0.image", photo).AssertProp("variants.0.available", true).
		AssertProp("variants.2.available", false)
	shop.Get(photo).AssertOK().AssertHeader("Content-Type", "image/png")
	shop.Get(fmt.Sprintf("/catalog-media/%d/thumbnail", blue)).AssertOK()
	shop.Get("/products/demo-quaderno-esaurito").AssertOK().AssertProp("product.available", false)
	shop.Get("/products/demo-prodotto-bozza").AssertNotFound()
	shop.Get("/products/demo-categoria-disattivata").AssertNotFound()
	shop.Get("/products/demo-varianti-da-completare").AssertNotFound()
}

func TestInitialSetupPreservesAnExistingCatalogWhenDemoIsRejected(t *testing.T) {
	client := tests.NewAdmin(t)
	if err := db.Table("catalog_brands").Insert(client.Context(), db.Values{"name": "Marchio esistente", "slug": "esistente"}); err != nil {
		t.Fatal(err)
	}
	form := setupValues(setupCode(t, client))
	client.Get(setupURL).AssertInertia("Admin/Setup").AssertProp("canInstallDemo", false)
	form.Set("demo", "on")
	client.From(setupURL).Post(setupURL, form).AssertRedirectBackWithErrors("demo")
	client.AssertDatabaseCount("users", 0)
	client.AssertDatabaseCount("media_files", 0)
	client.AssertDatabaseHas("store_identity", db.Values{"name": "", "primary_locale": "it"})
	form.Del("demo")
	client.From(setupURL).Post(setupURL, form).AssertRedirect("/admin/login")
	client.AssertDatabaseHas("catalog_brands", db.Values{"slug": "esistente"})
	client.AssertDatabaseCount("catalog_brands", 1)
}

func TestInitialSetupDemoStorageFailureLeavesCodeUsable(t *testing.T) {
	root := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(root, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{"CATALOG_MEDIA_ROOT": root}))
	form := setupValues(setupCode(t, client))
	form.Set("demo", "on")
	client.From(setupURL).Post(setupURL, form).AssertStatus(http.StatusInternalServerError)
	client.AssertDatabaseCount("users", 0)
	client.AssertDatabaseCount("catalog_products", 0)
	client.AssertDatabaseCount("media_files", 0)
	client.AssertDatabaseHas("store_identity", db.Values{"name": ""})
	form.Del("demo")
	client.From(setupURL).Post(setupURL, form).AssertRedirect("/admin/login")
	client.AssertDatabaseCount("users", 1)
}

func setupCode(t *testing.T, client *laraveltest.Client) string {
	t.Helper()
	code, err := adminsetup.IssueCode(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return code
}

func setupValues(code string) url.Values {
	return url.Values{
		"token": {code}, "name": {"Primo Proprietario"}, "email": {strings.ToUpper(setupEmail)},
		"password": {setupPassword}, "password_confirmation": {setupPassword},
		"store_name": {"Negozio iniziale"}, "primary": {"en"}, "italian": {"on"}, "english": {"on"},
	}
}

func TestSetupFrenchPrimary(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	form := setupValues(setupCode(t, admin))
	form.Del("english")
	form.Del("italian")
	form.Set("fr", "on")
	form.Set("de", "on")
	form.Set("primary", "fr")
	admin.From(setupURL).Post(setupURL, form).AssertRedirect("/admin/login")
	shop.Get("/").AssertOK().AssertHeader("Content-Language", "fr")
	shop.Get("/de").AssertOK().AssertHeader("Content-Language", "de")
}
