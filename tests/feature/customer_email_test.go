package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/mails"
	"app/models"
	"app/tests"
)

func TestCustomerChangesEmailAndVerifiesOnlyTheLatestAddress(t *testing.T) {
	stores := laraveltest.Env(map[string]string{"CACHE_STORE": "database", "SESSION_DRIVER": "database"})
	client := tests.New(t, stores)
	mailbox := mailtest.New(client)
	const original = "first-address@example.test"
	const next = "second-address@example.test"
	const occupied = "unavailable-address@example.test"
	const login = "/en/login"
	const account = "/en/account"
	const page = account + "/email"
	createVerifiedCustomer(t, client, occupied, models.PrivateCustomer)
	client.Post("/en/register", signup(original)).AssertRedirect("/en/verify-email").AssertAuthenticated()
	verification := func(index int, email, version string) *url.URL {
		t.Helper()
		outbox := mailbox.Queued[mails.CustomerVerification]()
		if len(outbox) != index || !outbox[index-1].Email.HasTo(email) {
			t.Fatalf("expected verification number %d for the current address", index)
		}
		link := mustParseLink(t, outbox[index-1].Mailable.URL)
		if !strings.HasPrefix(link.Path, "/en/verify-email/") || link.Query().Get("version") != version {
			t.Fatal("expected a signed link scoped to the current access version and language")
		}
		return link
	}
	first := verification(1, original, "0")
	client.Get(first.RequestURI()).AssertRedirect(account)
	id := catalogID(t, client, "customers", "email", original)
	admin := tests.AdminOnSharedDatabase(t, client, stores)
	digest, err := hash.Make(admin.Context(), registrationPassword)
	if err != nil {
		t.Fatal(err)
	}
	operator := models.User{ID: id, Name: "Operatore", Email: original, Password: digest,
		IsAdmin: true, AdminRoleID: new(models.OwnerRoleID), AdminActive: true}
	if err := model.Create(admin.Context(), &operator); err != nil {
		t.Fatal(err)
	}
	admin.Post("/admin/login", credentials(original, registrationPassword)).AssertRedirect("/admin").AssertAuthenticated()
	other := client.NewBrowser()
	other.Post(login, credentials(original, registrationPassword)).AssertRedirect(account)
	guest := client.NewBrowser()
	guest.Get(page).AssertRedirect(login)
	guest.PostJSON(page, map[string]string{"email": next}).AssertUnauthorized()
	guest.Post("/en/forgot-password", url.Values{"email": {original}}).AssertRedirect("/en/forgot-password")
	reset := mustParseLink(t, mailbox.Queued[mails.CustomerPasswordReset]()[0].Mailable.URL)
	guest.Get(reset.RequestURI()).AssertProp("email", original)

	client.Get(page).AssertInertia("Shop/Customer/Email").AssertHeader("Cache-Control", "no-store").
		AssertProp("email", original).AssertProp("revision", 0)
	form := url.Values{"email": {next}, "current_password": {"incorrect-password"}, "revision": {"0"}}
	client.From(page).Post(page, form).AssertRedirectBackWithErrors("current_password").
		AssertSessionMissingInput("current_password")
	form.Set("current_password", registrationPassword)
	form.Set("email", occupied)
	client.From(page).Post(page, form).AssertRedirectBackWithErrors("email")
	form.Set("email", next)
	form.Set("revision", "1")
	client.From(page).Post(page, form).AssertRedirectBackWithErrors("revision")
	form.Set("revision", "0")
	form.Set("email", strings.ToUpper(original))
	client.Post(page, form).AssertRedirect(account).AssertAuthenticated()
	client.AssertDatabaseHas("customers", db.Values{"email": original, "access_version": 0, "revision": 0})

	form.Set("email", strings.ToUpper(next))
	client.Post(page, form).AssertRedirect(login).AssertGuest()
	second := verification(2, next, "1")
	client.AssertDatabaseHas("customers", db.Values{"email": next, "active": true, "access_version": 1,
		"revision": 1, "email_verified_at": nil, "email_verification_exempt": false})
	client.AssertDatabaseMissing("shop_sessions", db.Values{"user_id": id})
	other.Get(account).AssertRedirect(login).AssertGuest()
	admin.Get("/admin").AssertOK().AssertAuthenticated()
	guest.Get(reset.RequestURI()).AssertPropMissing("token")
	client.From(login).Post(login, credentials(original, registrationPassword)).AssertRedirectBackWithErrors("email")
	client.Post(login, credentials(next, registrationPassword)).AssertAuthenticated()
	client.Get(account).AssertRedirect("/en/verify-email")
	client.Get(page).AssertProp("email", next).AssertProp("revision", 1)

	form.Set("email", original)
	form.Set("revision", "1")
	client.Post(page, form).AssertRedirect(login).AssertGuest()
	latest := verification(3, original, "2")
	client.Get(latest.RequestURI()).AssertRedirect(login)
	client.WithoutRedirects().Post(login, credentials(original, registrationPassword)).AssertRedirect(latest.RequestURI())
	client.Get(first.RequestURI()).AssertForbidden()
	client.Get(second.RequestURI()).AssertForbidden()
	client.Get(account).AssertRedirect("/en/verify-email")
	client.Get(latest.RequestURI()).AssertRedirect(account)
	client.Get(account).AssertOK().AssertProp("profile.email", original)
	client.AssertDatabaseCount("customers", 2)
}
