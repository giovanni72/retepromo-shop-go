package feature_test

import (
	"testing"

	"app/database/factories"
	"app/tests"
)

func TestLanguageIsolationAcrossAdminAndStorefront(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	for revision, policy := range []struct {
		primary          string
		italian, english bool
	}{
		{"it", true, true}, {"en", true, true}, {"en", false, true}, {"it", true, false},
	} {
		owner.PutJSON(presentationPath+"/languages", map[string]any{
			"primary": policy.primary, "italian": policy.italian, "english": policy.english, "revision": revision,
		}).AssertRedirect(presentationPath)
		for _, locale := range []string{"it", "en"} {
			guest := admin.NewBrowser()
			guest.PostJSON("/admin/language", map[string]string{"locale": locale, "target": "login"}).AssertRedirect("/admin/login")
			guest.Get("/admin/login").AssertProp("adminLocale", locale)
			shop.Get("/login").AssertProp("storeLocale", policy.primary).AssertHeader("Content-Language", policy.primary)
			guest.PostJSON("/admin/login", map[string]string{}).AssertUnprocessable().AssertJSONPath("errors.email.0", loginRequired(locale))
			shop.PostJSON("/login", map[string]string{}).AssertUnprocessable().AssertJSONPath("errors.email.0", loginRequired(policy.primary))
		}
	}
}

func loginRequired(locale string) string {
	if locale == "en" {
		return "Enter your email address."
	}
	return "Inserisci l’indirizzo email."
}
