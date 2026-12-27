package feature_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/mails"
	"app/models"
	"app/tests"
)

func TestRegistrationFieldRefreshKeepsProfileWithoutCreatingAnAccount(t *testing.T) {
	browser := tests.New(t)
	const registration = "/en/register"
	browser.Get(registration).AssertHeader("Cache-Control", "no-store").AssertProp("initialType", "private")
	form := url.Values{
		"customer_type": {"business"}, "email": {"checkout@example.test"}, "first_name": {"Ada"},
		"password": {"Ignored-by-refresh!"}, "password_confirmation": {"Ignored-by-refresh!"},
	}
	browser.WithoutRedirects().Post(registration+"/fields", form).AssertStatus(http.StatusSeeOther).
		AssertRedirect(registration).AssertSessionMissingInput("password").AssertSessionMissingInput("password_confirmation")
	browser.Get(registration).AssertInertia("Shop/Auth/Register").
		AssertProp("initialType", "business").AssertProp("initialValues.email", "checkout@example.test").
		AssertProp("initialValues.first_name", "Ada").AssertPropMissing("initialValues.password")
	browser.AssertDatabaseCount("customers", 0)
	browser.From(registration).WithoutRedirects().Post(registration, form).
		AssertRedirectBackWithErrors("last_name").AssertSessionMissingInput("password")
	browser.Get(registration).AssertProp("initialType", "business").AssertProp("initialValues.first_name", "Ada").
		AssertPropMissing("initialValues.password")
}

func TestRegistrationPrecognitionValidatesCredentialsBeforeSubmission(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	const email = "live-validation@example.test"
	const password = "A-password-for-the-customer"
	emailCheck := client.WithPrecognition().WithHeader("Precognition-Validate-Only", "email")
	passwordCheck := client.WithPrecognition().WithHeader("Precognition-Validate-Only", "password")

	emailCheck.PostJSON("/register", map[string]string{"email": "invalid"}).AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Inserisci un indirizzo email valido.").AssertJSONMissingPath("errors.password")
	emailCheck.PostJSON("/en/register", map[string]string{"email": "invalid"}).AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Enter a valid email address.")
	emailCheck.PostJSON("/register", map[string]string{"email": email}).AssertSuccessfulPrecognition()
	passwordCheck.PostJSON("/register", map[string]string{"password": "short"}).AssertUnprocessable().
		AssertJSONPath("errors.password.0", "Usa almeno 12 caratteri.").AssertJSONMissingPath("errors.password.1").
		AssertJSONMissingPath("errors.email")
	passwordCheck.PostJSON("/register", map[string]string{"password": password}).AssertSuccessfulPrecognition()
	passwordCheck.PostJSON("/register", map[string]string{"password": password, "password_confirmation": "mismatch"}).
		AssertUnprocessable().AssertJSONPath("errors.password.0", "Le password non coincidono.")
	passwordCheck.PostJSON("/register", map[string]string{"password": password, "password_confirmation": password}).
		AssertSuccessfulPrecognition()
	client.AssertDatabaseCount("customers", 0)
	emails.AssertNothingSent()

	client.Post("/register", url.Values{
		"first_name": {"Ada"}, "last_name": {"Rossi"}, "email": {email},
		"password": {password}, "password_confirmation": {password},
	}).AssertRedirect("/verify-email").AssertAuthenticated()
	client.AssertDatabaseCount("customers", 1)
	client.NewBrowser().WithPrecognition().WithHeader("Precognition-Validate-Only", "email").
		PostJSON("/register", map[string]string{"email": email}).AssertSuccessfulPrecognition()
}

func TestCustomerAuthValidationUsesStorefrontLanguage(t *testing.T) {
	shop := tests.New(t)
	const password = "A-password-for-the-customer"
	registration := map[string]string{
		"first_name": "Ada", "last_name": "Rossi", "email": "customer@example.test",
		"password": password, "password_confirmation": "mismatch",
	}
	shop.PostJSON("/en/register", registration).AssertUnprocessable().
		AssertJSONPath("errors.password.0", "The passwords do not match.")
	shop.PostJSON("/register", registration).AssertUnprocessable().
		AssertJSONPath("errors.password.0", "Le password non coincidono.")
	shop.PostJSON("/en/login", map[string]string{"email": "invalid"}).AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Enter a valid email address.").
		AssertJSONPath("errors.password.0", "Enter your password.")
	shop.PostJSON("/en/forgot-password", map[string]string{"email": "invalid"}).AssertUnprocessable().
		AssertJSONPath("errors.email.0", "Enter a valid email address.")
	shop.PostJSON("/en/reset-password", map[string]string{
		"email": "customer@example.test", "token": "test-token",
		"password": password, "password_confirmation": "mismatch",
	}).AssertUnprocessable().AssertJSONPath("errors.password.0", "The passwords do not match.")
	shop.AssertDatabaseCount("customers", 0)
}

func TestCustomersRegisterVerifyLogInAndOut(t *testing.T) {
	client := tests.New(t)
	emails := mailtest.New(client)
	const email = "customer@example.test"
	const password = "A-password-for-the-customer"

	client.Get("/account").AssertRedirect("/login")
	client.Get("/login").AssertOK().AssertInertia("Shop/Auth/Login")
	client.Get("/register").AssertOK().AssertInertia("Shop/Auth/Register")
	registration := url.Values{
		"first_name": {"Ada"}, "last_name": {"Rossi"}, "email": {strings.ToUpper(email)},
		"password": {password}, "password_confirmation": {"mismatch"},
	}
	client.From("/register").Post("/register", registration).
		AssertRedirectBackWithErrors("password").AssertSessionMissingInput("password")
	registration.Set("password_confirmation", password)
	client.Post("/register", registration).AssertRedirect("/verify-email").AssertAuthenticated()
	client.AssertDatabaseHas("customers", db.Values{"email": email, "first_name": "Ada", "phone": nil})
	client.AssertDatabaseMissing("customers", db.Values{"email": email, "password": password})
	client.AssertDatabaseMissing("users", db.Values{"email": email})
	client.Get("/account").AssertRedirect("/verify-email")
	client.Get("/verify-email").AssertOK().AssertInertia("Shop/Auth/VerifyEmail").AssertProp("email", email)

	queued := emails.Queued[mails.CustomerVerification]()
	if len(queued) != 1 || !queued[0].Email.HasTo(email) {
		t.Fatal("attesa una conferma email al cliente")
	}
	link := mustParseLink(t, queued[0].Mailable.URL)
	client.Get(link.RequestURI() + "&extra=changed").AssertForbidden()
	client.Get(link.RequestURI()).AssertRedirect("/account")
	client.Get("/account").AssertOK().AssertHeader("Cache-Control", "no-store").
		AssertInertia("Shop/Account").AssertProp("profile.firstName", "Ada").
		AssertProp("profile.email", email).AssertPropMissing("profile.password")
	client.Post("/logout", nil).AssertRedirect("/login").AssertGuest()
	if _, err := db.Table("customers").WhereEq("email", email).Update(client.Context(), db.Values{"preferred_locale": "en"}); err != nil {
		t.Fatal(err)
	}
	client.Get("/account").AssertRedirect("/login")
	client.Post("/login", credentials(email, password)).AssertRedirect("/account").AssertAuthenticated()
	client.Post("/logout", nil).AssertGuest()
	client.Post("/login", credentials(email, password)).AssertRedirect("/en/account").AssertAuthenticated()
	client.Post("/logout", nil).AssertGuest()
	client.From("/register").Post("/register", registration).AssertRedirectBackWithErrors("email").AssertGuest()
}

func TestCustomerChangesPasswordAndRevokesSessionsAndResetLinks(t *testing.T) {
	stores := laraveltest.Env(map[string]string{"CACHE_STORE": "database", "SESSION_DRIVER": "database"})
	client := tests.New(t, stores)
	emails := mailtest.New(client)
	const email = "change-password@example.test"
	const current = "Previous-password-2026"
	const next = "Next-password-2026"
	digest, err := hash.Make(client.Context(), current)
	if err != nil {
		t.Fatal(err)
	}
	customer := models.Customer{Email: email, FirstName: "Ada", LastName: "Rossi", Password: digest,
		EmailVerifiedAt: new(time.Now())}
	if err := model.Create(client.Context(), &customer); err != nil {
		t.Fatal(err)
	}
	const account = "/en/account"
	const page = account + "/password"
	guest, otherDevice := client.NewBrowser(), client.NewBrowser()
	guest.Get(page).AssertRedirect("/en/login")
	guest.PostJSON(page, map[string]string{"current_password": current}).AssertUnauthorized()
	guest.Post("/en/forgot-password", url.Values{"email": {email}}).AssertRedirect("/en/forgot-password")
	reset := mustParseLink(t, emails.Queued[mails.CustomerPasswordReset]()[0].Mailable.URL)
	guest.Get(reset.RequestURI()).AssertProp("email", email)
	for _, browser := range []*laraveltest.Client{client, otherDevice} {
		browser.Post("/en/login", credentials(email, current)).AssertRedirect(account)
		browser.Get(page).AssertInertia("Shop/Customer/Password").AssertHeader("Cache-Control", "no-store")
	}
	form := url.Values{"current_password": {"Incorrect-current-password"}, "password": {next}, "password_confirmation": {next}}
	client.From(page).Post(page, form).AssertRedirectBackWithErrors("current_password").
		AssertSessionMissingInput("current_password").AssertSessionMissingInput("password")
	otherDevice.Get(account).AssertOK()
	form.Set("current_password", current)
	form.Set("password_confirmation", "Different-confirmation")
	client.From(page).Post(page, form).AssertRedirectBackWithErrors("password").
		AssertSessionMissingInput("password_confirmation")
	client.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "access_version": 0, "revision": 0, "password": digest})
	form.Set("password_confirmation", next)
	client.Post(page, form).AssertRedirect("/en/login").AssertGuest()
	otherDevice.Get(account).AssertRedirect("/en/login").AssertGuest()
	guest.Get(reset.RequestURI()).AssertPropMissing("token")
	client.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "access_version": 1, "revision": 1})
	client.From("/en/login").Post("/en/login", credentials(email, current)).AssertRedirectBackWithErrors("email")
	client.Post("/en/login", credentials(email, next)).AssertRedirect(account).AssertAuthenticated()
}

func TestCustomerAndAdminAuthAreIsolatedOnSharedDatabase(t *testing.T) {
	stores := laraveltest.Env(map[string]string{"CACHE_STORE": "database", "SESSION_DRIVER": "database"})
	shop := tests.New(t, stores)
	admin := tests.AdminOnSharedDatabase(t, shop, stores)
	shopMail := mailtest.New(shop)
	adminMail := mailtest.New(admin)

	const email = "shared@example.test"
	const customerPassword = "A-password-for-the-customer"
	const adminPassword = "A-different-admin-password"
	customerHash, err := hash.Make(shop.Context(), customerPassword)
	if err != nil {
		t.Fatal(err)
	}
	customer := models.Customer{
		FirstName: "Ada", LastName: "Rossi", Email: email, Password: customerHash,
		EmailVerifiedAt: new(time.Now()),
	}
	if err := model.Create(shop.Context(), &customer); err != nil {
		t.Fatal(err)
	}
	adminHash, err := hash.Make(admin.Context(), adminPassword)
	if err != nil {
		t.Fatal(err)
	}
	user := models.User{ID: customer.ID, Name: "Paolo", Email: email, Password: adminHash, IsAdmin: true, AdminRoleID: new(models.OwnerRoleID), AdminActive: true}
	if err := model.Create(admin.Context(), &user); err != nil {
		t.Fatal(err)
	}

	shop.Get("/admin/login").AssertNotFound()
	admin.Get("/login").AssertNotFound()
	shop.From("/login").Post("/login", credentials(email, adminPassword)).AssertRedirectBackWithErrors("email")
	admin.From("/admin/login").Post("/admin/login", credentials(email, customerPassword)).AssertRedirectBackWithErrors("email")

	shopCookie := shop.Post("/login", credentials(email, customerPassword)).
		AssertRedirect("/account").AssertAuthenticatedAs(&customer).AssertCookiePresent("retepromo_shop_session").
		Cookie("retepromo_shop_session")
	adminCookie := admin.Post("/admin/login", credentials(email, adminPassword)).
		AssertRedirect("/admin").AssertAuthenticatedAs(&user).AssertCookiePresent("retepromo_admin_session").
		Cookie("retepromo_admin_session")
	if shopCookie.Domain != "" || adminCookie.Domain != "" || shopCookie.Path != "/" || adminCookie.Path != "/admin" || !shopCookie.HttpOnly || !adminCookie.HttpOnly {
		t.Fatal("i cookie di sessione devono essere host-only e HttpOnly")
	}
	admin.NewBrowser().WithCookie(adminCookie.Name, shopCookie.Value).Get("/admin").AssertRedirect("/admin/login")
	shop.NewBrowser().WithCookie(shopCookie.Name, adminCookie.Value).Get("/account").AssertRedirect("/login")

	shopGuest := shop.NewBrowser()
	adminGuest := admin.NewBrowser()
	shopGuest.Get("/forgot-password").AssertOK().AssertInertia("Shop/Auth/ForgotPassword")
	shopGuest.Post("/forgot-password", url.Values{"email": {email}}).AssertRedirect("/forgot-password")
	adminGuest.Post("/admin/forgot-password", url.Values{"email": {email}}).AssertRedirect("/admin/forgot-password")
	customerEmails := shopMail.Queued[mails.CustomerPasswordReset]()
	adminEmails := adminMail.Queued[mails.AdminPasswordReset]()
	if len(customerEmails) != 1 || len(adminEmails) != 1 {
		t.Fatal("atteso un link di recupero per ciascun account, anche a parità di ID")
	}
	customerLink := mustParseLink(t, customerEmails[0].Mailable.URL)
	adminLink := mustParseLink(t, adminEmails[0].Mailable.URL)
	customerToken := strings.TrimPrefix(customerLink.Path, "/reset-password/")
	adminToken := strings.TrimPrefix(adminLink.Path, "/admin/reset-password/")
	shopGuest.Get("/reset-password/" + adminToken + "?" + adminLink.RawQuery).AssertOK().AssertInertia("Shop/Auth/ResetPassword").AssertPropMissing("token")
	adminGuest.Get("/admin/reset-password/" + customerToken + "?" + customerLink.RawQuery).AssertOK().AssertInertia("Admin/ResetPassword").AssertPropMissing("token")
	shopGuest.Get(customerLink.RequestURI()).AssertOK().AssertInertia("Shop/Auth/ResetPassword").AssertProp("token", customerToken)
	adminGuest.Get(adminLink.RequestURI()).AssertOK().AssertInertia("Admin/ResetPassword").AssertProp("token", adminToken)

	const newPassword = "A-new-password-for-the-customer"
	reset := url.Values{"email": {email}, "token": {customerToken}, "password": {newPassword}, "password_confirmation": {newPassword}}
	shopGuest.Post("/reset-password", reset).AssertRedirect("/login").AssertGuest()
	shopGuest.Get(customerLink.RequestURI()).AssertOK().AssertInertia("Shop/Auth/ResetPassword").AssertPropMissing("token")
	shop.Get("/account").AssertRedirect("/login")
	shopGuest.From("/login").Post("/login", credentials(email, customerPassword)).AssertRedirectBackWithErrors("email")
	shopGuest.Post("/login", credentials(email, newPassword)).AssertRedirect("/account").AssertAuthenticatedAs(&customer)
	admin.Get("/admin").AssertOK().AssertInertia("Admin/Dashboard")

	shopGuest.Post("/logout", nil).AssertGuest()
	admin.Get("/admin").AssertOK()
	shop.Post("/login", credentials(email, newPassword)).AssertRedirect("/account")
	admin.Post("/admin/logout", nil).AssertGuest()
	shop.Get("/account").AssertOK()
}

func credentials(email, password string) url.Values {
	return url.Values{"email": {email}, "password": {password}}
}

func mustParseLink(t *testing.T, rawURL string) *url.URL {
	t.Helper()
	link, err := url.Parse(rawURL)
	if err != nil || link.Host == "" || link.Path == "" {
		t.Fatal("atteso un link assoluto nell’email")
	}
	return link
}

func TestShopLoginAttemptsShareTheLimitAcrossLanguages(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	form := map[string]string{"email": "customer@example.test", "password": "wrong"}
	for range 5 {
		shop.PostJSON("/login", form).AssertUnprocessable().AssertJSONPath("errors.email.0", "Email o password non valide.")
	}
	shop.PostJSON("/en/login", form).AssertStatus(429).AssertGuest().
		AssertHeader("Retry-After", "12").
		AssertJSONPath("errors.email.0", "Too many login attempts. Please try again in 12 seconds.")
}
