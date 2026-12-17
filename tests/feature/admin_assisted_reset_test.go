package feature_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/support/adminaccess"
	"app/tests"
)

const assistedReset = "/admin/reset"

func TestAdminAssistedRecoveryUsesPrivateFileAndRevokesSessionsAndEmailLinks(t *testing.T) {
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{"CACHE_STORE": "database", "SESSION_DRIVER": "database"}))
	mailbox := mailtest.New(client)
	admin := client.Create(factories.User.State(factories.Admin))
	device := client.NewBrowser()
	device.Post("/admin/login", credentials(admin.Email, "password")).AssertRedirect("/admin").AssertAuthenticatedAs(&admin)
	client.Post(passwordRequestPath, url.Values{"email": {admin.Email}}).AssertRedirect(passwordRequestPath)
	messages := mailbox.Queued[mails.AdminPasswordReset]()
	if len(messages) != 1 {
		t.Fatal("expected a reset email")
	}
	emailLink, err := url.Parse(messages[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	firstPath := filepath.Join(dir, "first token")
	first := issueAdminRecovery(t, client, strings.ToUpper(admin.Email), firstPath)
	client.CommandArgs([]string{"admin:reset-token", "--email", admin.Email, "--output", firstPath}).AssertFailed()
	content, err := os.ReadFile(firstPath)
	if err != nil || strings.TrimSpace(string(content)) != first {
		t.Fatal("an existing output file was changed")
	}
	digest := sha256.Sum256([]byte(first))
	client.AssertDatabaseHas("admin_assisted_resets", db.Values{"user_id": admin.ID, "digest": hex.EncodeToString(digest[:])})

	second := issueAdminRecovery(t, client, admin.Email, filepath.Join(dir, "second"))
	if first == second {
		t.Fatal("rotation reused the previous code")
	}
	client.Get(assistedReset).AssertInertia("Admin/AssistedReset").
		AssertHeader("Cache-Control", "no-store").AssertPropMissing("token").AssertDontSee(second)
	form := url.Values{"token": {first}, "password": {"New-password-from-recovery"}, "password_confirmation": {"New-password-from-recovery"}}
	client.From(assistedReset).Post(assistedReset, form).AssertRedirectBackWithErrors("token")
	form.Set("token", strings.ToUpper(second))
	form.Set("password_confirmation", "Mismatch-for-confirmation")
	client.From(assistedReset).Post(assistedReset, form).AssertRedirectBackWithErrors("password").
		AssertSessionMissingInput("token").AssertSessionMissingInput("password").AssertSessionMissingInput("password_confirmation")
	form.Set("password_confirmation", form.Get("password"))
	client.WithoutRedirects().Post(assistedReset, form).AssertRedirect("/admin/login").AssertGuest()
	client.AssertDatabaseMissing("admin_assisted_resets", db.Values{"user_id": admin.ID})
	client.AssertDatabaseHas("operation_events", db.Values{"resource": "admin_assisted_reset", "administrator_id": nil})
	client.From(assistedReset).Post(assistedReset, form).AssertRedirectBackWithErrors("token")
	client.Get(emailLink.RequestURI()).AssertPropMissing("token")
	device.Get("/admin/orders").AssertRedirect("/admin/login")
	client.From("/admin/login").Post("/admin/login", credentials(admin.Email, "password")).AssertRedirectBackWithErrors("email")
	client.Post("/admin/login", credentials(admin.Email, form.Get("password"))).AssertRedirect("/admin").AssertAuthenticated()
}

func TestAdminAssistedCodesExpireAndRespectCredentialChanges(t *testing.T) {
	client := tests.NewAdmin(t)
	admin := client.Create(factories.User.State(factories.Admin))
	regular := client.Create(factories.User)
	dir := t.TempDir()
	denied := filepath.Join(dir, "regular")
	client.CommandArgs([]string{"admin:reset-token", "--email", regular.Email, "--output", denied}).AssertFailed()
	if _, err := os.Stat(denied); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a file was created for a regular user")
	}
	expired := issueAdminRecovery(t, client, admin.Email, filepath.Join(dir, "expired"))
	client.Travel(adminaccess.RecoveryLifetime)
	form := url.Values{"token": {expired}, "password": {"Password-after-expiry"}, "password_confirmation": {"Password-after-expiry"}}
	client.From(assistedReset).Post(assistedReset, form).AssertRedirectBackWithErrors("token")

	current := issueAdminRecovery(t, client, admin.Email, filepath.Join(dir, "current"))
	if err := adminaccess.ChangePassword(client.Context(), &admin, "password", "Changed-from-account"); err != nil {
		t.Fatal(err)
	}
	form.Set("token", current)
	client.From(assistedReset).Post(assistedReset, form).AssertRedirectBackWithErrors("token")
	client.Post("/admin/login", credentials(admin.Email, "Changed-from-account")).AssertRedirect("/admin")
}

func issueAdminRecovery(t *testing.T, client *laraveltest.Client, email, output string) string {
	t.Helper()
	result := client.CommandArgs([]string{"admin:reset-token", "--email", email, "--output", output}).AssertSuccessful()
	info, err := os.Stat(output)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("recovery file permissions = %o", info.Mode().Perm())
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(data))
	if len(token) != adminaccess.RecoveryCodeLength || strings.Contains(result.Stdout+result.Stderr, token) {
		t.Fatal("the code has an invalid length or appeared in console output")
	}
	return token
}
