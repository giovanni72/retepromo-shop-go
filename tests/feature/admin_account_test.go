package feature_test

import (
	"image/png"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/mails"
	"app/tests"
)

const adminAccount = "/admin/account"

func TestAdminAccountUpdatesCredentialsAndRevokesOtherSessions(t *testing.T) {
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		"CACHE_STORE": "database", "SESSION_DRIVER": "database",
	}))
	user := client.Create(factories.User.State(factories.Admin))
	otherUser := client.Create(factories.User.State(factories.Admin))
	emails := mailtest.New(client)
	guest := client.NewBrowser()
	guest.Get(adminAccount).AssertRedirect("/admin/login")
	client.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")
	otherDevice := client.NewBrowser()
	otherDevice.Post("/admin/login", credentials(user.Email, "password")).AssertRedirect("/admin")

	client.Get(adminAccount).AssertInertia("Admin/Account").AssertProp("profile.email", user.Email)
	client.PutJSON(adminAccount, map[string]string{"email": user.Email, "name": "Ada"}).AssertRedirect(adminAccount)
	otherDevice.Get(adminAccount).AssertProp("profile.name", "Ada")
	client.PutJSON(adminAccount, map[string]string{"email": otherUser.Email, "name": "Ada", "current_password": "password"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0", "Questo indirizzo email è già in uso.")
	const updatedEmail = "updated-admin@example.test"
	client.PutJSON(adminAccount, map[string]string{"email": updatedEmail, "name": "Ada"}).
		AssertUnprocessable().AssertJSONPath("errors.current_password.0", "La password attuale non è corretta.")

	guest.Post(passwordRequestPath, url.Values{"email": {user.Email}}).AssertRedirect(passwordRequestPath)
	mail := emails.Queued[mails.AdminPasswordReset]()
	if len(mail) != 1 {
		t.Fatalf("expected one administrator reset email, got %d", len(mail))
	}
	reset, err := url.Parse(mail[0].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}

	client.PutJSON(adminAccount, map[string]string{"email": updatedEmail, "name": "Ada", "current_password": "password"}).
		AssertRedirect("/admin/login").AssertGuest()
	otherDevice.Get(adminAccount).AssertRedirect("/admin/login")
	guest.Get(reset.Path + "?email=" + updatedEmail).AssertPropMissing("token")
	client.From("/admin/login").Post("/admin/login", credentials(user.Email, "password")).AssertRedirectBackWithErrors("email")
	client.Post("/admin/login", credentials(updatedEmail, "password")).AssertRedirect("/admin")
	otherDevice.Post("/admin/login", credentials(updatedEmail, "password")).AssertRedirect("/admin")

	const nextPassword = "Nuova-password-personale-2026"
	guest.Post(passwordRequestPath, url.Values{"email": {updatedEmail}}).AssertRedirect(passwordRequestPath)
	mail = emails.Queued[mails.AdminPasswordReset]()
	if len(mail) != 2 {
		t.Fatalf("expected a reset email for the new address, got %d emails", len(mail))
	}
	reset, err = url.Parse(mail[1].Mailable.URL)
	if err != nil {
		t.Fatal(err)
	}
	guest.Get(reset.RequestURI()).AssertProp("email", updatedEmail)
	passwordForm := map[string]string{
		"current_password": "password", "password": nextPassword, "password_confirmation": "wrong confirmation",
	}
	client.PutJSON(adminAccount+"/password", passwordForm).AssertUnprocessable().AssertJSONPath("errors.password.0", "Le password non coincidono.")
	passwordForm["password_confirmation"] = nextPassword
	client.PutJSON(adminAccount+"/password", passwordForm).AssertRedirect("/admin/login").AssertGuest()
	otherDevice.Get(adminAccount).AssertRedirect("/admin/login")
	guest.Get(reset.RequestURI()).AssertPropMissing("token")
	client.From("/admin/login").Post("/admin/login", credentials(updatedEmail, "password")).AssertRedirectBackWithErrors("email")
	client.Post("/admin/login", credentials(updatedEmail, nextPassword)).AssertRedirect("/admin")
}

func TestAdminAccountLanguageAndAvatarArePersonal(t *testing.T) {
	client := tests.NewAdmin(t)
	emails := mailtest.New(client)
	owner := client.Create(factories.User.State(factories.Admin))
	ownerBrowser := client.NewBrowser().ActingAs(&owner)
	ownerBrowser.PostJSON("/admin/settings/roles", map[string]any{
		"name": "Catalogo", "permissions": []string{"products.read"},
	}).AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, ownerBrowser, "admin_roles", "name", "Catalogo")
	ownerBrowser.PostJSON("/admin/settings/administrators", map[string]any{
		"name": "Ada", "email": "ada@example.test", "password": "Password-Ada-di-prova", "role_id": roleID,
	}).AssertRedirect("/admin/settings/administrators")
	client.Post("/admin/login", credentials("ada@example.test", "Password-Ada-di-prova")).AssertRedirect("/admin")
	client.Get(adminAccount).AssertInertia("Admin/Account").AssertProp("profile.role", "Catalogo")
	client.Get("/admin/settings/administrators").AssertForbidden()
	client.PutJSON(adminAccount+"/language", map[string]string{"locale": "xx"}).AssertUnprocessable()
	client.PutJSON(adminAccount+"/language", map[string]string{"locale": "fr"}).AssertRedirect(adminAccount)
	client.Get(adminAccount).AssertProp("adminLocale", "fr").AssertProp("profile.locale", "fr")
	client.PutJSON(adminAccount+"/language", map[string]string{"locale": "en"}).AssertRedirect(adminAccount)
	english := client.Get(adminAccount).AssertProp("adminLocale", "en").AssertProp("profile.locale", "en")
	if !strings.Contains(english.Body, `<html lang="en">`) {
		t.Fatal("administrator account HTML has the wrong language")
	}
	otherDevice := client.NewBrowser()
	otherDevice.Post("/admin/login", credentials("ada@example.test", "Password-Ada-di-prova")).AssertRedirect("/admin")
	otherDevice.Get(adminAccount).AssertProp("adminLocale", "en")
	ownerBrowser.Get(adminAccount).AssertProp("adminLocale", "it")

	client.WithHeader("Accept", "application/json").Upload(adminAccount+"/avatar", nil, webtest.FakeFile("avatar", "invalid.png", 50)).
		AssertUnprocessable()
	client.Upload(adminAccount+"/avatar", nil, webtest.FakeImage("avatar", "ada.png", 320, 180)).AssertRedirect(adminAccount)
	user, err := db.Table("users").WhereEq("email", "ada@example.test").Value[string](client.Context(), "admin_avatar_version")
	if err != nil || user == "" {
		t.Fatalf("avatar version unavailable: %v", err)
	}
	photo := adminAccount + "/avatar?v=" + user
	client.Get(adminAccount).AssertProp("profile.avatar", photo).AssertProp("admin.avatar", photo)
	ownerBrowser.Get(photo).AssertNotFound()
	client.NewBrowser().Get(photo).AssertRedirect("/admin/login")
	response := client.Get(photo).AssertOK().AssertHeader("Content-Type", "image/png").AssertHeader("Cache-Control", "no-store")
	image, err := png.DecodeConfig(strings.NewReader(response.Body))
	if err != nil || image.Width != 256 || image.Height != 256 {
		t.Fatalf("expected a 256×256 PNG, got %v, %v", image, err)
	}
	client.DeleteJSON(adminAccount+"/avatar", nil).AssertRedirect(adminAccount)
	client.Get(photo).AssertNotFound()
	client.Get(adminAccount).AssertProp("profile.avatar", "")
	client.AssertDatabaseCount("admin_avatars", 0)
	client.Post("/admin/logout", nil).AssertRedirect("/admin/login")
	client.Get("/admin/login").AssertProp("adminLocale", "en")
	client.Get(passwordRequestPath).AssertProp("adminLocale", "en")
	client.Post(passwordRequestPath, url.Values{"email": {"ada@example.test"}}).AssertRedirect(passwordRequestPath)
	mail := emails.Queued[mails.AdminPasswordReset]()
	if len(mail) != 1 || mail[0].Email.Subject != "Reset your administrator password" {
		t.Fatal("administrator reset email did not use the account language")
	}
}
