package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

func TestExpiredInertiaFormsGoBackWithANotice(t *testing.T) {
	credentials := url.Values{"email": {"chi@example.test"}, "password": {"password"}}

	admin := tests.NewAdmin(t)
	const adminLogin = "/admin/login"
	crossSite := admin.WithHeader("Sec-Fetch-Site", "cross-site").From(adminLogin).WithoutRedirects()
	crossSite.WithHeader("X-Inertia", "true").Post(adminLogin, credentials).
		AssertStatus(303).AssertRedirect(adminLogin)
	admin.Get(adminLogin).AssertProp("status", "La pagina è scaduta. Riprova.")
	crossSite.Post(adminLogin, credentials).AssertForbidden().AssertHeader("X-CSRF-Error", "token-mismatch")

	admin.Post("/admin/language", url.Values{"locale": {"en"}, "target": {"login"}}).AssertRedirect(adminLogin)
	admin.WithHeader("Sec-Fetch-Site", "cross-site").WithHeader("X-Inertia", "true").From(adminLogin).WithoutRedirects().
		Post(adminLogin, credentials).AssertStatus(303).AssertRedirect(adminLogin)
	admin.Get(adminLogin).AssertProp("status", "The page expired. Please try again.")

	shop := tests.New(t)
	shop.WithHeader("Sec-Fetch-Site", "cross-site").WithHeader("X-Inertia", "true").From("/login").WithoutRedirects().
		Post("/login", credentials).AssertStatus(303).AssertRedirect("/login")
	shop.Get("/login").AssertProp("status", "La pagina è scaduta. Riprova.")

	shop.WithHeader("Sec-Fetch-Site", "cross-site").WithHeader("X-Inertia", "true").From("/en/login").WithoutRedirects().
		Post("/en/login", credentials).AssertStatus(303).AssertRedirect("/en/login")
	shop.Get("/en/login").AssertProp("status", "The page expired. Please try again.")
}
