package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/tests"
)

const passwordRequestPath = "/admin/forgot-password"
const passwordRequestStatus = "Se l’indirizzo è associato a un amministratore, riceverai un’email per reimpostare la password."

func TestAdminCanResetPasswordFromEmail(t *testing.T) {
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		"CACHE_STORE": "database", "SESSION_DRIVER": "database",
	}))
	emails := mailtest.New(client)
	admin := client.Create(factories.User.State(factories.Admin))
	otherDevice := client.NewBrowser()
	otherDevice.Post("/admin/login", url.Values{
		"email": {admin.Email}, "password": {"password"},
	}).AssertRedirect("/admin").AssertAuthenticatedAs(&admin)
	otherDevice.Get(passwordRequestPath).AssertRedirect("/admin")

	client.Get(passwordRequestPath).AssertOK().AssertInertia("Admin/ForgotPassword")
	client.Post(passwordRequestPath, url.Values{"email": {strings.ToUpper(admin.Email)}}).
		AssertRedirect(passwordRequestPath).AssertSessionHas("status", passwordRequestStatus)
	queued := emails.Queued[mails.AdminPasswordReset]()
	if len(queued) != 1 {
		t.Fatalf("email di recupero in coda: %d, attesa 1", len(queued))
	}
	sent := queued[0]
	if !sent.Email.HasTo(admin.Email) || sent.Email.Subject != "Reimposta la password di amministrazione" {
		t.Fatal("email di recupero con destinatario o oggetto inatteso")
	}
	if !strings.Contains(sent.Email.Text, "60 minuti") || !strings.Contains(sent.Email.Text, sent.Mailable.URL) {
		t.Fatal("manca il contenuto dell’email di recupero")
	}
	link, err := url.Parse(sent.Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	token, validPath := strings.CutPrefix(link.Path, "/admin/reset-password/")
	if !validPath || token == "" || link.Query().Get("email") != admin.Email {
		t.Fatal("link di recupero incompleto")
	}
	client.Get(link.RequestURI()).AssertOK().AssertInertia("Admin/ResetPassword").
		AssertProp("email", admin.Email).AssertProp("token", token)

	client.From(link.RequestURI()).Post("/admin/language", url.Values{
		"target": {"reset"}, "locale": {"en"}, "email": {admin.Email}, "token": {token},
	}).AssertRedirect(link.RequestURI())
	client.Get(link.RequestURI()).AssertProp("adminLocale", "en").AssertProp("token", token)
	client.From(link.RequestURI()).Post("/admin/language", url.Values{
		"target": {"reset"}, "locale": {"it"}, "email": {admin.Email}, "token": {token},
	}).AssertRedirect(link.RequestURI())

	const newPassword = "A-new-password-for-the-admin"
	form := url.Values{
		"token": {token}, "email": {admin.Email}, "password": {newPassword}, "password_confirmation": {"mismatch"},
	}
	client.From(link.RequestURI()).Post("/admin/reset-password", form).
		AssertRedirectBackWithErrors("password").AssertSessionMissingInput("token").
		AssertSessionMissingInput("password").AssertSessionMissingInput("password_confirmation")
	form.Set("password_confirmation", newPassword)
	client.WithoutRedirects().Post("/admin/reset-password", form).AssertRedirect("/admin/login").AssertGuest()
	client.Get("/admin/login").AssertOK().AssertInertia("Admin/Login").
		AssertProp("status", "Password aggiornata. Accedi con la nuova password.")
	client.Get(link.RequestURI()).AssertOK().AssertInertia("Admin/ResetPassword").AssertPropMissing("token")
	client.From(link.RequestURI()).Post("/admin/reset-password", form).AssertRedirectBackWithErrors("token")
	otherDevice.Get("/admin").AssertRedirect("/admin/login")
	for _, resource := range []string{"admin_reset_link", "admin_password_reset"} {
		client.AssertDatabaseHas("operation_events", db.Values{"area": "access", "resource": resource, "resource_key": strconv.FormatInt(admin.ID, 10), "administrator_id": nil})
	}

	client.From("/admin/login").Post("/admin/login", url.Values{
		"email": {admin.Email}, "password": {"password"},
	}).AssertRedirectBackWithErrors("email").AssertGuest()
	client.Post("/admin/login", url.Values{
		"email": {admin.Email}, "password": {newPassword},
	}).AssertRedirect("/admin").AssertAuthenticatedAs(&admin)
}

func TestAdminPasswordResetDoesNotDiscloseAccounts(t *testing.T) {
	client := tests.NewAdmin(t)
	emails := mailtest.New(client)
	user := client.Create(factories.User)

	client.From(passwordRequestPath).Post(passwordRequestPath, url.Values{"email": {"indirizzo-non-valido"}}).
		AssertRedirectBackWithErrors("email")
	for _, email := range []string{user.Email, "missing@example.test"} {
		client.Post(passwordRequestPath, url.Values{"email": {email}}).
			AssertRedirect(passwordRequestPath).AssertSessionHas("status", passwordRequestStatus)
	}
	emails.AssertNothingSent()
}

func TestAdminPasswordResetLinkExpires(t *testing.T) {
	client := tests.NewAdmin(t)
	emails := mailtest.New(client)
	admin := client.Create(factories.User.State(factories.Admin))

	for range 2 {
		client.Post(passwordRequestPath, url.Values{"email": {admin.Email}}).AssertRedirect(passwordRequestPath)
	}
	queued := emails.Queued[mails.AdminPasswordReset]()
	if len(queued) != 1 {
		t.Fatalf("email di recupero in coda: %d, attesa 1", len(queued))
	}
	link, err := url.Parse(queued[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	client.Travel(time.Hour + time.Second)
	client.Get(link.RequestURI()).AssertOK().AssertInertia("Admin/ResetPassword").AssertPropMissing("token")
}
