package feature_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/customerrecords"
	"app/tests"
)

func TestCustomerAssistedRecoveryCommandUsesPrivateFileAndLocalizedForm(t *testing.T) {
	shop := tests.New(t, laraveltest.Env(map[string]string{"CACHE_STORE": "database", "SESSION_DRIVER": "database"}))
	mailbox := mailtest.New(shop)
	customer := createVerifiedCustomer(t, shop, "customer-cli-recovery@example.test", models.PrivateCustomer)
	const initial = "Original-customer-password!"
	const updated = "Replaced-customer-password!"
	hashed, err := hash.Make(shop.Context(), initial)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("customers").WhereEq("id", customer.ID).Update(shop.Context(), db.Values{"password": hashed}); err != nil {
		t.Fatal(err)
	}
	device := shop.NewBrowser()
	device.Post("/login", credentials(customer.Email, initial)).AssertRedirect("/account")
	shop.Post("/forgot-password", url.Values{"email": {customer.Email}}).AssertRedirect("/forgot-password")
	messages := mailbox.Queued[mails.CustomerPasswordReset]()
	if len(messages) != 1 {
		t.Fatal("attesa una richiesta di recupero via email")
	}
	emailLink := mustParseLink(t, messages[0].Mailable.URL)

	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first token")
	first := issueCustomerRecovery(t, shop, strings.ToUpper(customer.Email), firstPath)
	device.Get("/account").AssertOK()
	shop.Get(emailLink.RequestURI()).AssertProp("email", customer.Email)
	shop.CommandArgs([]string{"customer:reset-token", "--email", customer.Email, "--output", firstPath}).AssertFailed()
	content, err := os.ReadFile(firstPath)
	if err != nil || strings.TrimSpace(string(content)) != first {
		t.Fatal("il file già esistente è stato modificato")
	}
	digest := sha256.Sum256([]byte(first))
	shop.AssertDatabaseHas("customer_assisted_resets", db.Values{"customer_id": customer.ID, "digest": hex.EncodeToString(digest[:])})

	unknown := filepath.Join(dir, "unknown")
	shop.CommandArgs([]string{"customer:reset-token", "--email", "unknown@example.test", "--output", unknown}).AssertFailed()
	if _, err := os.Stat(unknown); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("è stato creato un file per un account inesistente")
	}
	second := issueCustomerRecovery(t, shop, customer.Email, filepath.Join(dir, "second"))
	if first == second {
		t.Fatal("la rotazione ha riutilizzato il codice precedente")
	}

	const reset = "/en/account/reset"
	shop.Get(reset).AssertInertia("Shop/Auth/AssistedReset").
		AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer").AssertPropMissing("token")
	form := url.Values{"token": {first}, "password": {updated}, "password_confirmation": {updated}}
	shop.From(reset).Post(reset, form).AssertRedirectBackWithErrors("token")
	form.Set("token", second)
	form.Set("password_confirmation", "Different-confirmation!")
	shop.From(reset).Post(reset, form).AssertRedirectBackWithErrors("password").
		AssertSessionMissingInput("token").AssertSessionMissingInput("password").AssertSessionMissingInput("password_confirmation")
	form.Set("password_confirmation", updated)
	shop.WithoutRedirects().Post(reset, form).AssertStatus(http.StatusSeeOther).AssertRedirect("/en/login").AssertGuest()
	shop.From(reset).Post(reset, form).AssertRedirectBackWithErrors("token")
	shop.AssertDatabaseMissing("customer_assisted_resets", db.Values{"customer_id": customer.ID})
	shop.Get(emailLink.RequestURI()).AssertPropMissing("token")
	device.Get("/account").AssertRedirect("/login")
	shop.Post("/en/login", credentials(customer.Email, updated)).AssertRedirect("/en/account").AssertAuthenticated()
}

func TestAdminIssuesCustomerRecoveryCodeOnlyOnAuthorizedPost(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	customer := createVerifiedCustomer(t, shop, "admin-code-recovery@example.test", models.PrivateCustomer)
	recovery := fmt.Sprintf("/admin/catalog/customers/%d/recovery", customer.ID)
	form := url.Values{"revision": {"0"}, "confirm": {"true"}}
	admin.NewBrowser().Get(recovery).AssertRedirect("/admin/login")
	admin.Get(recovery).AssertInertia("Admin/Customers/Recovery").AssertPropMissing("code")

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura clienti senza recupero", "permissions": []string{"customers.read"}}).
		AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura clienti senza recupero")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	viewer := admin.NewBrowser().ActingAs(&employee)
	viewer.Get(recovery).AssertForbidden()
	viewer.Post(recovery, form).AssertForbidden()
	admin.Post(recovery, url.Values{"revision": {"0"}}).AssertUnprocessable().AssertPropMissing("code")
	result := admin.Post(recovery, form).AssertOK().AssertHeader("Cache-Control", "no-store").
		AssertHeader("Referrer-Policy", "no-referrer").AssertProp("revision", 1)
	code := result.Prop[string]("code")
	if len(code) != customerrecords.RecoveryCodeLength {
		t.Fatal("il codice non ha la lunghezza attesa")
	}
	admin.Post(recovery, form).AssertStatus(http.StatusConflict).AssertPropMissing("code")
	admin.Get(recovery).AssertPropMissing("code")
	admin.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "access_version": 1})
	shop.Travel(customerrecords.RecoveryLifetime)
	const reset = "/account/reset"
	shop.From(reset).Post(reset, url.Values{
		"token": {code}, "password": {"Password-after-expiry!"}, "password_confirmation": {"Password-after-expiry!"},
	}).AssertRedirectBackWithErrors("token")
}

func issueCustomerRecovery(t *testing.T, client *laraveltest.Client, email, output string) string {
	t.Helper()
	result := client.CommandArgs([]string{"customer:reset-token", "--email", email, "--output", output}).AssertSuccessful()
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("permessi del file di recupero: %o", info.Mode().Perm())
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	code := strings.TrimSpace(string(data))
	if len(code) != customerrecords.RecoveryCodeLength || strings.Contains(result.Stdout+result.Stderr, code) {
		t.Fatal("lunghezza inattesa del codice o codice presente nell’output del terminale")
	}
	return code
}
