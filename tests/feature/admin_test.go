package feature_test

import (
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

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

func TestAdminLoginAttemptsShareOnlyTheSameIPv6Network(t *testing.T) {
	client := tests.NewAdmin(t).FreezeSecond()
	owner := client.Create(factories.User.State(factories.Admin))
	const path = "/admin/login"
	for range 5 {
		client.WithIP("2001:db8:1:2::1").PostJSON(path, map[string]string{"email": owner.Email, "password": "wrong"}).AssertUnprocessable()
	}
	valid := map[string]string{"email": owner.Email, "password": "password"}
	client.WithIP("2001:db8:1:2::2").PostJSON(path, valid).AssertStatus(429).AssertGuest().
		AssertHeader("Retry-After", "12").
		AssertJSONPath("errors.email.0", "Troppi tentativi di accesso. Riprova tra 12 secondi.")
	client.WithIP("2001:db8:1:3::1").Post(path, credentials(owner.Email, "password")).AssertAuthenticated()
}

func TestLoginAttemptsAreSeparateByEmailAndResetAfterSignIn(t *testing.T) {
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{"CACHE_STORE": "database"})).FreezeSecond()
	owner := client.Create(factories.User.State(factories.Admin))
	const path = "/admin/login"
	for range 4 {
		client.PostJSON(path, map[string]string{"email": owner.Email, "password": "wrong"}).AssertUnprocessable()
	}
	client.Post(path, credentials(owner.Email, "password")).AssertAuthenticated()
	client.Post("/admin/logout", nil).AssertGuest()
	client.Post(path, credentials(owner.Email, "password")).AssertAuthenticated()
	client.Post("/admin/logout", nil).AssertGuest()
	client.Travel(time.Minute)
	for range 5 {
		client.PostJSON(path, map[string]string{"email": strings.ToUpper(owner.Email), "password": "wrong"}).AssertUnprocessable()
	}
	client.PostJSON(path, map[string]string{"email": owner.Email, "password": "password"}).AssertStatus(429).AssertGuest().
		AssertHeader("Retry-After", "12").
		AssertJSONPath("errors.email.0", "Troppi tentativi di accesso. Riprova tra 12 secondi.")
	client.PostJSON(path, map[string]string{"email": "other@example.test", "password": "wrong"}).AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Email o password non valide.")
	client.Travel(12 * time.Second)
	client.Post(path, credentials(owner.Email, "password")).AssertAuthenticated()
}

func TestAdminAccessEventsInOperations(t *testing.T) {
	admin := tests.NewAdmin(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin.Post("/admin/login", credentials(owner.Email, "wrong")).AssertGuest()
	admin.AssertDatabaseMissing("operation_events", db.Values{"resource": "admin_login"})
	admin.Post("/admin/login", credentials(owner.Email, "password")).AssertAuthenticated()
	admin.Post("/admin/logout", nil).AssertGuest()
	rows := admin.NewBrowser().ActingAs(&owner).Get(operationLogPath + "?area=access").AssertOK()
	rows.AssertProp("events.data.0.resource", "admin_logout").AssertProp("events.data.1.resource", "admin_login").
		AssertProp("events.data.0.administrator_id", owner.ID).AssertProp("events.data.1.resource_key", strconv.FormatInt(owner.ID, 10))
}
