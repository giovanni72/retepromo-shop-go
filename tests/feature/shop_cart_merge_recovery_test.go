package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/support/cart"
	"app/tests"
)

func TestBlockedGuestCartMergeCanBeRecoveredWithoutLosingItems(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	create := func(slug string) int64 {
		t.Helper()
		data := catalogProductData(slug, slug)
		data["status"], data["manage_stock"], data["tax_class_id"] = "published", false, tax
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
		return catalogID(t, admin, "catalog_products", "slug", slug)
	}
	common, guestOnly := create("merce-in-entrambi-i-carrelli"), create("merce-solo-ospite")
	customer := createVerifiedCustomer(t, shop, "merge-recovery@example.test", models.PrivateCustomer)
	account := shop.NewBrowser().ActingAs(&customer)
	account.PostJSON("/cart/items", map[string]any{"product_id": common, "quantity": 999996}).AssertRedirect("/cart?country=IT")
	guest := shop.NewBrowser()
	guest.PostJSON("/cart/items", map[string]any{"product_id": common, "quantity": 4}).AssertRedirect("/cart?country=IT")
	guest.PostJSON("/cart/items", map[string]any{"product_id": guestOnly, "quantity": 2}).AssertRedirect("/cart?country=IT")
	guestCart, err := cart.Carts.WhereNull("customer_id").First[cart.Cart](shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	accountCart := catalogID(t, shop, "shop_carts", "customer_id", customer.ID)
	accountRow := catalogID(t, shop, "shop_cart_items", "cart_id", accountCart)
	sourceRow, err := cart.Items.WhereEq("cart_id", guestCart.ID).WhereEq("product_id", common).Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	guestOnlyRow := catalogID(t, shop, "shop_cart_items", "product_id", guestOnly)
	originalSource := fmt.Sprintf("/en/cart/items/%d?scope=guest", sourceRow)
	uniqueSource := fmt.Sprintf("/en/cart/items/%d?scope=guest", guestOnlyRow)
	targetAsGuest := fmt.Sprintf("/en/cart/items/%d?scope=guest", accountRow)

	guest.DeleteJSON(uniqueSource, map[string]any{"revision": 2}).AssertNotFound()
	signedIn := guest.ActingAs(&customer)
	signedIn.Get("/en/cart").AssertProp("mergePending", true).
		AssertProp("pendingGuest.revision", 2).AssertProp("pendingGuest.lines.0.quantity", 4).
		AssertProp("pendingGuest.lines.1.id", guestOnlyRow).AssertProp("quote.lines.0.quantity", 999996)
	signedIn.Get("/en/cart?view=minicart").AssertJSONPath("canCheckout", false)
	signedIn.Get("/en/checkout").AssertProp("mergePending", true).AssertPropMissing("reviewToken")

	retry := map[string]any{"guest_revision": 2, "country": "IT"}
	account.PostJSON("/en/cart/merge", retry).AssertNotFound()
	account.PutJSON(originalSource, map[string]any{"revision": 2, "quantity": 2}).AssertNotFound()
	signedIn.DeleteJSON(targetAsGuest, map[string]any{"revision": 1}).AssertNotFound()
	signedIn.PostJSON("/en/cart/merge", retry).AssertUnprocessable().AssertJSONPath("errors.merge.0",
		"Reduce quantities or remove some items from either cart, then try again.")
	signedIn.PutJSON(originalSource, map[string]any{"revision": 1, "quantity": 2}).AssertUnprocessable()
	signedIn.AssertDatabaseHas("shop_cart_items", db.Values{"id": sourceRow, "quantity": 4}).
		AssertDatabaseHas("shop_cart_items", db.Values{"id": accountRow, "quantity": 999996})

	signedIn.Post(uniqueSource, url.Values{"_method": {"DELETE"}, "revision": {"2"}, "country": {"IT"}}).
		AssertRedirect("/en/cart?country=IT")
	signedIn.Get("/en/cart").AssertProp("mergePending", true).AssertProp("pendingGuest.revision", 3).
		AssertPropMissing("pendingGuest.lines.1")
	signedIn.WithoutRedirects().Post(originalSource, url.Values{
		"_method": {"PUT"}, "revision": {"3"}, "quantity": {"2"}, "country": {"IT"},
	}).AssertStatus(302)
	signedIn.PostJSON("/en/cart/merge", retry).AssertUnprocessable().AssertJSONPath("errors.merge.0",
		"The guest cart has changed. Reload the cart and try again.")
	signedIn.Post("/en/cart/merge", url.Values{"guest_revision": {"4"}, "country": {"IT"}}).
		AssertRedirect("/en/cart?country=IT").AssertCookieExpired(cart.GuestCookieName)
	signedIn.Get("/en/cart").AssertProp("pendingGuest", nil).AssertProp("mergePending", false).
		AssertProp("revision", 2).AssertProp("quote.lines.0.quantity", 999998)
	signedIn.AssertDatabaseMissing("shop_carts", db.Values{"id": guestCart.ID}).
		AssertDatabaseHas("shop_cart_items", db.Values{"id": accountRow, "quantity": 999998})

	if _, err := db.Exec(shop.Context(), `INSERT INTO shop_cart_items (cart_id, product_id, quantity, name, code)
		SELECT ?, 1000000 + n, 2, 'Articolo non più a catalogo', 'OLD-' || n FROM generate_series(1, 99) AS n`, accountCart); err != nil {
		t.Fatal(err)
	}
	oldRow := catalogID(t, shop, "shop_cart_items", "code", "OLD-1")
	secondGuest := shop.NewBrowser()
	secondGuest.PostJSON("/cart/items", map[string]any{"product_id": guestOnly, "quantity": 2}).AssertRedirect("/cart?country=IT")
	secondGuest = secondGuest.ActingAs(&customer)
	secondGuest.Get("/cart").AssertProp("mergePending", true).AssertProp("pendingGuest.lines.0.product_id", guestOnly)
	secondGuest.PostJSON("/cart/merge", map[string]any{"guest_revision": 1}).AssertUnprocessable()
	secondGuest.DeleteJSON(fmt.Sprintf("/cart/items/%d", oldRow), map[string]any{"revision": 2, "country": "IT"}).
		AssertRedirect("/cart?country=IT")
	secondGuest.Get("/cart").AssertProp("mergePending", false).AssertProp("revision", 4)
	secondGuest.AssertDatabaseCount("shop_cart_items", cart.ItemLimit).
		AssertDatabaseHas("shop_cart_items", db.Values{"cart_id": accountCart, "product_id": guestOnly, "quantity": 2})
}
