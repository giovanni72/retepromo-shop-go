package feature_test

import (
	"fmt"
	"testing"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/support/cart"
	"app/tests"
)

func TestGuestCartOutlivesTheWebSessionAndExpiresAtThirtyDays(t *testing.T) {
	shop := tests.New(t).FreezeSecond()
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	data := catalogProductData("merce-carrello-temporaneo", "MERCE-TEMPORANEA")
	data["status"], data["stock"] = "published", 12
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", data["slug"])
	add := map[string]any{"product_id": product, "quantity": 2}

	shop.Get("/cart").AssertProp("cartQuantity", 0).AssertCookieMissing(cart.GuestCookieName)
	shop.AssertDatabaseCount("shop_carts", 0)
	response := shop.WithoutRedirects().PostJSON("/cart/items", add).AssertStatus(302).AssertCookiePresent(cart.GuestCookieName)
	saved := response.Cookie(cart.GuestCookieName)
	if !saved.HttpOnly || saved.Path != "/" || saved.MaxAge != 30*24*60*60 {
		t.Fatal("il cookie del carrello non ha durata e attributi attesi")
	}
	old, err := db.Table("shop_carts").WhereNull("customer_id").First[cart.Cart](shop.Context())
	if err != nil {
		t.Fatal(err)
	}
	if old.ExpiresAt == nil || !old.ExpiresAt.Equal(date.Now(shop.Context()).Add(30*24*time.Hour)) {
		t.Fatal("scadenza del carrello diversa da trenta giorni")
	}
	raw := *old.GuestToken
	legacy := shop.NewBrowser().WithSession(map[string]any{"shop_cart_token": raw})
	legacy.Get("/cart").AssertProp("cartQuantity", 2).AssertCookie(cart.GuestCookieName, raw)
	freshSession := shop.NewBrowser().WithCookie(cart.GuestCookieName, raw)
	freshSession.Get("/en/cart").AssertProp("cartQuantity", 2)
	shop.NewBrowser().Get("/cart").AssertProp("cartQuantity", 0)
	if err := cart.CheckoutDrafts.Insert(shop.Context(), db.Values{"cart_id": old.ID, "details": db.NewJSON(map[string]string{})}); err != nil {
		t.Fatal(err)
	}

	customer := createVerifiedCustomer(t, shop, "permanent-cart@example.test", models.PrivateCustomer)
	account := shop.NewBrowser().ActingAs(&customer)
	account.PostJSON("/cart/items", add).AssertRedirect("/cart?country=IT")
	shop.Travel(30*24*time.Hour - time.Second)
	freshSession.Get("/cart").AssertProp("cartQuantity", 2)
	shop.Travel(time.Second)
	freshSession.Get("/cart").AssertProp("cartQuantity", 0)
	freshSession.Get("/checkout").AssertRedirect("/cart")
	line := catalogID(t, shop, "shop_cart_items", "cart_id", old.ID)
	freshSession.DeleteJSON(fmt.Sprintf("/cart/items/%d", line), map[string]any{"revision": 1}).AssertNotFound()
	freshSession.PutJSON("/cart/coupon", map[string]any{"revision": 1, "code": "QUALCOSA"}).AssertUnprocessable()
	shop.PostJSON("/cart/items", add).AssertRedirect("/cart?country=IT")
	shop.Get("/en/cart").AssertProp("cartQuantity", 2).AssertProp("revision", 1)
	shop.AssertDatabaseHas("shop_carts", db.Values{"id": old.ID, "revision": 1})
	shop.AssertDatabaseCount("shop_carts", 3)

	if err := cart.PruneExpired(shop.Context()); err != nil {
		t.Fatal(err)
	}
	shop.AssertDatabaseMissing("shop_carts", db.Values{"id": old.ID})
	shop.AssertDatabaseMissing("shop_cart_items", db.Values{"id": line})
	shop.AssertDatabaseMissing("shop_checkout_drafts", db.Values{"cart_id": old.ID})
	shop.Get("/cart").AssertProp("cartQuantity", 2)
	shop.NewBrowser().ActingAs(&customer).Get("/cart").AssertProp("cartQuantity", 2)
}
