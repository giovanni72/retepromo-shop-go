package feature_test

import (
	"app/bootstrap"
	"app/database/factories"
	"app/support/adminaccess"
	"app/tests"
	"context"
	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"net/http"
	"testing"
)

func TestTranslationPersonalDraft(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"}))
	panel := admin.Context()
	bootstrap.BindPreview(func(context.Context) context.Context { return panel }, shop.Context())
	owner := admin.Create(factories.User.State(factories.Admin))
	login := admin.Post("/admin/login", credentials(owner.Email, "password")).AssertRedirect("/admin")
	var token string
	for _, c := range (&http.Response{Header: login.Header}).Cookies() {
		if c.Name == adminaccess.PreviewCookie {
			token = cookie.Unescape(c.Value)
		}
	}
	const path = "/admin/settings/translations"
	const target = path + "?area=shop&locale=it"
	const preview = "/login?translation_preview=shop"
	form := map[string]any{"locale": "it", "area": "shop", "revision": 0, "action": "draft", "payload": `[{"key":"Cart","value":"Borsa"},{"key":"Password","value":"Parola segreta"}]`}
	admin.PutJSON(path, form).AssertRedirect(target)
	admin.Get(path).AssertProp("changes.Cart", "Borsa").AssertProp("revision", 0)
	admin.PutJSON(path, form).AssertUnprocessable()
	shop.Get(preview).AssertNotFound()
	shop.NewBrowser().WithCookie(adminaccess.PreviewCookie, token).Get(preview).AssertProp("phrases.shop.Cart", "Borsa").AssertHeader("Cache-Control", "no-store")
	shop.NewBrowser().WithCookie(adminaccess.PreviewCookie, token).Get("/checkout?translation_preview=shop").AssertNotFound()
	other := admin.NewBrowser().ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	other.Get(path).AssertPropMissing("changes.Cart")
	version, err := db.Table("translation_drafts").Select("version").First[int64](panel)
	if err != nil {
		t.Fatal(err)
	}
	form["draftVersion"] = version
	other.PutJSON(path, map[string]any{"locale": "it", "area": "shop", "revision": 0, "payload": `[{"key":"Password","value":"Altra parola"}]`}).AssertRedirect(target)
	form["revision"] = 1
	admin.PutJSON(path, form).AssertUnprocessable()
	form["reviewed"] = true
	form["action"] = "selected"
	form["selected"] = []string{"Cart"}
	admin.PutJSON(path, form).AssertRedirect(target)
	admin.Get(path).AssertProp("published.Cart", "Borsa").AssertProp("changes.Password", "Parola segreta").AssertProp("revision", 2)
	shop.Get("/login").AssertProp("phrases.shop.Cart", "Borsa").AssertProp("phrases.shop.Password", "Altra parola")
}
