package feature_test

import (
	"net/url"
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestAdminAccessFormsRememberGuestLanguageAndOnlyRestoreEmail(t *testing.T) {
	client := tests.NewAdmin(t)
	admin := client.Create(factories.User.State(factories.Admin))
	const login = "/admin/login"
	page := client.Get(login).AssertProp("adminLocale", "it").AssertHeader("Cache-Control", "no-store")
	if page.Prop[string]("csrfToken") == "" {
		t.Fatal("login page is missing its CSRF token")
	}
	client.Post("/admin/language", url.Values{"locale": {"en"}, "target": {"login"}}).AssertRedirect(login)
	client.Get(login).AssertProp("adminLocale", "en")
	client.From(login).WithoutRedirects().Post(login, url.Values{
		"email": {admin.Email}, "password": {"incorrect-password"},
	}).AssertRedirect(login)
	client.Get(login).AssertProp("oldEmail", admin.Email).
		AssertProp("errors.email", "The email or password is incorrect.").
		AssertDontSee("incorrect-password")
	client.Post("/admin/language", url.Values{"locale": {"it"}, "target": {"forgot"}}).AssertRedirect(passwordRequestPath)
	client.Get(passwordRequestPath).AssertProp("adminLocale", "it")
	client.PostJSON("/admin/language", map[string]string{"locale": "en", "target": "//example.test"}).AssertUnprocessable()
	client.PostJSON("/admin/language", map[string]string{"locale": "de", "target": "login"}).AssertUnprocessable()
	client.Post(login, url.Values{"email": {admin.Email}, "password": {"password"}}).AssertRedirect("/admin")
	client.Get("/admin").AssertAuthenticatedAs(&admin)
	client.Post("/admin/logout", url.Values{}).AssertRedirect(login).AssertGuest()
}
