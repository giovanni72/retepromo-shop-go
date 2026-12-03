package feature_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/tests"
)

func TestAdminCanLogInAndOut(t *testing.T) {
	client := tests.NewAdmin(t)
	const email = "admin@example.test"
	const password = "A-password-for-the-feature-test"

	client.Command("admin:create",
		laraveltest.Answer("Nome", "Giulia"),
		laraveltest.Answer("Email", strings.ToUpper(email)),
		laraveltest.Answer("Password (almeno 12 caratteri)", password),
		laraveltest.Answer("Conferma password", password),
	).AssertSuccessful()
	client.AssertDatabaseHas("users", db.Values{"email": email, "is_admin": true})
	client.AssertDatabaseMissing("users", db.Values{"email": email, "password": password})

	client.Get("/admin").AssertRedirect("/admin/login")
	client.Get("/admin/login").AssertOK().AssertInertia("Admin/Login").AssertPropMissing("admin")
	client.From("/admin/login").Post("/admin/login", url.Values{
		"email":    {strings.ToUpper(email)},
		"password": {password},
	}).AssertRedirect("/admin").AssertAuthenticated()
	client.Get("/admin").AssertOK().AssertInertia("Admin/Dashboard").AssertProp("admin.name", "Giulia")
	client.Get("/admin/components").AssertOK().AssertInertia("Admin/Components")
	client.Get("/admin/login").AssertRedirect("/admin")

	client.Post("/admin/logout", nil).AssertRedirect("/admin/login").AssertGuest()
	client.Get("/admin").AssertRedirect("/admin/login")
	client.Get("/admin/components").AssertRedirect("/admin/login")
}

func TestRegularUserCannotAccessAdmin(t *testing.T) {
	client := tests.NewAdmin(t)
	user := client.Create(factories.User)

	client.From("/admin/login").Post("/admin/login", url.Values{
		"email":    {user.Email},
		"password": {"password"},
	}).AssertRedirectBackWithErrors("email").AssertGuest()

	client.ActingAs(&user).Get("/admin").AssertForbidden()
	client.ActingAs(&user).Get("/admin/components").AssertForbidden()
}

func TestAdminLoginValidatesInputAndLimitsRepeatedAttempts(t *testing.T) {
	client := tests.NewAdmin(t)
	login := client.From("/admin/login")
	login.Post("/admin/login", url.Values{}).AssertRedirectBackWithErrors("email", "password")

	client.Freeze()
	invalid := url.Values{"email": {"admin@example.test"}, "password": {"wrong-password"}}
	for range 9 {
		login.Post("/admin/login", invalid).AssertRedirectBackWithErrors("email").AssertSessionMissingInput("password")
	}
	login.Post("/admin/login", invalid).AssertStatus(429)
}
