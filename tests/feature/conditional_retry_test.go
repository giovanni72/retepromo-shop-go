package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
)

func TestProfileLostCommit(t *testing.T) {
	for _, before := range []bool{false, true} {
		t.Run(map[bool]string{true: "rollback", false: "committed"}[before], func(t *testing.T) {
			shop := commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: "update customers set", before: before})
			customer := createVerifiedCustomer(t, shop, "lost-profile@example.test", models.PrivateCustomer)
			browser := shop.NewBrowser().ActingAs(&customer)
			input := map[string]any{"revision": 0, "customer_type": "private", "first_name": "Ada", "last_name": "Verdi"}
			const path = "/en/account/profile"
			if before {
				browser.PutJSON(path, input).AssertStatus(500)
				shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "revision": 0, "last_name": "Rossi"})
			}
			browser.PutJSON(path, input).AssertRedirect("/en/account")
			browser.PutJSON(path, input).AssertUnprocessable().AssertInvalid("revision")
			shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "revision": 1, "last_name": "Verdi"})
		})
	}
}

func TestDraftDeleteLostCommit(t *testing.T) {
	shop := commercialShop(t, "delete from shop_order_drafts")
	admin := tests.AdminOnSharedDatabase(t, shop)
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	const drafts = "/admin/orders/drafts"
	path := admin.WithoutRedirects().PostJSON(drafts, map[string]any{}).AssertStatus(302).Header.Get("Location")
	input := map[string]any{"revision": 0, "confirm": true}
	admin.DeleteJSON(path, input).AssertRedirect(drafts)
	admin.DeleteJSON(path, input).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_order_drafts", 0)
}

func TestFirstStepsLostCommit(t *testing.T) {
	shop := commercialShop(t, "update shop_first_steps set")
	admin := tests.AdminOnSharedDatabase(t, shop)
	user := admin.Create(factories.User.State(factories.Admin))
	services.From(admin.Context()).Managed = true
	if err := db.Table("shop_first_steps").Insert(shop.Context(), db.Values{"owner_id": user.ID}); err != nil {
		t.Fatal(err)
	}
	admin = admin.ActingAs(&user)
	for _, changed := range []bool{true, false} {
		admin.PostJSON("/admin/first-steps", map[string]string{"action": "welcome"}).AssertOK().AssertJSONPath("changed", changed)
	}
}

func TestProfileLostCommitWithoutVerification(t *testing.T) {
	fault := &lostReply{prefix: "commit-target", commitOn: "update customers set", blockStatus: true}
	shop := commercialFixture(t, fault)
	customer := createVerifiedCustomer(t, shop, "no-verification@example.test", models.PrivateCustomer)
	browser := shop.NewBrowser().ActingAs(&customer)
	input := map[string]any{"revision": 0, "customer_type": "private", "first_name": "Ada", "last_name": "Verdi"}
	browser.PutJSON("/en/account/profile", input).AssertStatus(500)
	if fault.calls.Load() != 1 || fault.statusReads.Load() != 2 {
		t.Fatalf("writes=%d verification reads=%d", fault.calls.Load(), fault.statusReads.Load())
	}
	shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "revision": 1, "last_name": "Verdi"})
	browser.PutJSON("/en/account/profile", input).AssertUnprocessable().AssertInvalid("revision")
}
