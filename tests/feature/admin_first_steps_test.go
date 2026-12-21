package feature_test

import (
	"net/url"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/mails"
	"app/support/checkout"
	"app/tests"
)

func TestManagedFirstSteps(t *testing.T) {
	root, _ := quotaShop(t)
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant", "SHOP_OWNER_EMAIL": setupEmail, "CATALOG_MEDIA_ROOT": root}))
	const path = "/admin/first-steps"
	c.Get(path).AssertRedirect("/admin/login")
	c.PostJSON(path, map[string]string{"action": "welcome"}).AssertStatus(401)
	form := setupValues(setupCode(t, c))
	form.Set("demo", "on")
	c.Post(setupURL, form).AssertRedirect("/admin/login")
	login := url.Values{"email": {setupEmail}, "password": {setupPassword}}
	c.Post("/admin/login", login).AssertAuthenticated()
	c.Get("/admin").AssertOK().AssertProp("firstSteps.assisted", false).AssertProp("firstSteps.welcomed", false).AssertProp("setupProgress.identity", false).AssertProp("setupProgress.product", false).AssertProp("setupProgress.email", false)
	c.Get(path).AssertOK().AssertHeader("Cache-Control", "no-store").AssertJSONPath("progress.product", false).AssertJSONPath("progress.draft", nil).AssertJSONPath("progress.emailPending", false).AssertJSONPath("state.assisted", false)
	ctx := c.Context()
	older := c.Create(factories.CatalogProduct)
	product := c.Create(factories.CatalogProduct)
	c.Get("/admin").AssertProp("setupProgress.draft.id", product.ID).AssertProp("setupProgress.draft.name", product.Name)
	if _, err := db.Table("catalog_products").WhereEq("id", older.ID).Update(ctx, db.Values{"updated_at": date.Now(ctx).Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	c.Get(path).AssertJSONPath("progress.draft.id", older.ID).AssertJSONPath("progress.product", false)
	if _, err := db.Table("catalog_products").WhereEq("id", product.ID).Update(ctx, db.Values{"status": "published", "tax_class_id": catalogID(t, c, "catalog_tax_classes", "name", "IVA 22% · IT")}); err != nil {
		t.Fatal(err)
	}
	if err := checkout.InitializeDefaults(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := checkout.Methods.WhereIn("kind", []string{checkout.Pickup, checkout.CashOnDelivery}).Update(ctx, db.Values{"active": true}); err != nil {
		t.Fatal(err)
	}
	testID, err := checkout.QueueEmailTest(ctx, "invite-test", setupEmail, "it", 0, mails.SMTPTestMessage{Subject: "Test", Text: "Test"})
	if err != nil {
		t.Fatal(err)
	}
	c.Get(path).AssertJSONPath("progress.draft", nil).AssertJSONPath("progress.emailPending", true).AssertJSONPath("progress.email", false)
	receipt := checkout.Receipts.WhereEq("id", testID)
	if _, err = receipt.Update(ctx, db.Values{"attempts": 1, "attempt_limit": 1}); err != nil {
		t.Fatal(err)
	}
	c.Get(path).AssertJSONPath("progress.emailPending", false).AssertJSONPath("progress.email", false)
	if _, err = receipt.Update(ctx, db.Values{"lease_until": date.Now(ctx).Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	c.Get(path).AssertJSONPath("progress.emailPending", true)
	if _, err = receipt.Update(ctx, db.Values{"sent_at": date.Now(ctx), "lease_until": nil}); err != nil {
		t.Fatal(err)
	}
	c.Get("/admin").AssertProp("setupProgress.product", true).AssertProp("setupProgress.shipping", true).AssertProp("setupProgress.payment", true).AssertProp("setupProgress.email", true).AssertProp("setupProgress.emailPending", false)
	if _, err := db.Table("store_smtp_settings").WhereEq("id", 1).Update(ctx, db.Values{"revision": 1}); err != nil {
		t.Fatal(err)
	}
	c.Get("/admin").AssertProp("setupProgress.email", false)
	c.PostJSON(path, map[string]string{"action": "bad"}).AssertUnprocessable()
	for _, first := range []bool{true, false} {
		c.PostJSON(path, map[string]string{"action": "welcome"}).AssertOK().AssertJSONPath("changed", first)
	}
	for _, action := range []string{"verify-taxes", "skip-logo", "hide"} {
		c.PostJSON(path, map[string]string{"action": action}).AssertOK()
	}
	other := c.NewBrowser()
	other.Post("/admin/login", login).AssertAuthenticated()
	other.Get("/admin").AssertPropMissing("setupProgress").AssertProp("firstSteps.hidden", true).AssertProp("firstSteps.welcomed", true)
	if _, err := db.Table("store_identity").WhereEq("id", 1).Update(c.Context(), db.Values{"legal_name": "Forma", "contact_email": setupEmail}); err != nil {
		t.Fatal(err)
	}
	other.Get(path).AssertOK().AssertJSONPath("progress.identity", true).AssertJSONPath("state.hidden", true).AssertJSONPath("state.taxesVerified", true).AssertJSONPath("state.logoSkipped", true)
	other.Get("/admin?first_steps=1").AssertProp("setupProgress.identity", true).AssertProp("firstSteps.taxesVerified", true).AssertProp("firstSteps.logoSkipped", true)
	other.PostJSON(path, map[string]string{"action": "show"}).AssertOK()
	c.Get("/admin").AssertProp("setupProgress.identity", true).AssertProp("firstSteps.hidden", false)
}

func TestNoAutomaticFirstStepsForExistingOwner(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"MANAGED_SHOP": "tenant"}))
	c = c.ActingAs(new(c.Create(factories.User.State(factories.Admin))))
	c.Get("/admin").AssertOK().AssertPropMissing("firstSteps").AssertPropMissing("setupProgress")
	c.Get("/admin/first-steps").AssertNotFound()
	c.PostJSON("/admin/first-steps", map[string]string{"action": "hide"}).AssertNotFound()
}
