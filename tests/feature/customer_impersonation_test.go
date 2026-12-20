package feature_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/cookie"
	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/bootstrap"
	"app/database/factories"
	"app/models"
	"app/support/adminaccess"
	"app/tests"
)

func TestCustomerImpersonation(t *testing.T) {
	shop := tests.New(t, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database"}))
	admin := tests.AdminOnSharedDatabase(t, shop, laraveltest.Env(map[string]string{"SESSION_DRIVER": "database", "SESSION_ENCRYPT": "true", "CACHE_STORE": "database"}))
	panel := admin.Context()
	bootstrap.BindPreview(func(context.Context) context.Context { return panel }, shop.Context())
	owner := admin.Create(factories.User.State(factories.Admin))
	customer := createVerifiedCustomer(t, shop, "assisted@example.test", models.PrivateCustomer)
	path := fmt.Sprintf("/admin/catalog/customers/%d/impersonate", customer.ID)
	admin.Post(path, nil).AssertRedirect("/admin/login")
	admin.Post("/admin/login", credentials(owner.Email, "password")).AssertRedirect("/admin")
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Solo lettura", "permissions": []string{"customers.read"}}).AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Solo lettura")
	viewer := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role
	}))
	admin.NewBrowser().ActingAs(&viewer).Post(path, nil).AssertForbidden()
	start := func() (*laraveltest.Client, string) {
		t.Helper()
		res := admin.WithoutRedirects().Post(path, nil).AssertStatus(303)
		for _, c := range (&http.Response{Header: res.Header}).Cookies() {
			if c.Name == adminaccess.PreviewCookie {
				return shop.NewBrowser().WithCookie(c.Name, cookie.Unescape(c.Value)), res.Header.Get("Location")
			}
		}
		t.Fatal("missing panel cookie")
		return nil, ""
	}
	enablePrintCheckout(t, admin)
	item := catalogProductData("assistenza", "ASSISTENZA")
	item["status"], item["price"], item["stock"], item["tax_class_id"] = "published", "12,20", 8, catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "assistenza")
	browser, url := start()
	browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 4}).AssertRedirect("/cart?country=IT")
	shop.Get(url).AssertForbidden().AssertGuest()
	browser.Get(url).AssertRedirect("/").AssertAuthenticated()
	browser.Get(url).AssertForbidden()
	browser.Get("/account").AssertOK().AssertProp("assistance.email", customer.Email).AssertProp("assistance.admin", owner.Name)
	browser.Post("/en/account/password", nil).AssertForbidden()
	browser.Post("/account/email", nil).AssertForbidden()
	browser.Get("/cart").AssertProp("cartQuantity", 0)
	browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_postal": "00100", "shipping_city": "Roma"})
	if err != nil {
		t.Fatal(err)
	}
	saveCheckoutForAddress(t, browser, address)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro stampa")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Alla consegna")
	review := browser.Get(fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shipping, payment)).AssertProp("cartQuantity", 2).Prop[string]("reviewToken")
	browser.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": review, "confirm": true}).AssertStatus(302)
	order := catalogID(t, shop, "shop_orders", "customer_id", customer.ID)
	shop.AssertDatabaseHas("shop_order_status_history", db.Values{"order_id": order, "revision": 0, "admin_id": owner.ID})
	shop.AssertDatabaseHas("shop_order_events", db.Values{"order_id": order, "action": "note", "administrator_id": owner.ID, "administrator_name": owner.Name})
	browser.Post("/logout", nil).AssertRedirect("/admin/catalog/customers").AssertGuest()
	for _, resource := range []string{"customer_assistance_start", "customer_assistance_end"} {
		shop.AssertDatabaseHas("operation_events", db.Values{"resource": resource, "administrator_id": owner.ID, "resource_key": fmt.Sprint(customer.ID)})
	}
	browser.Get("/account").AssertRedirect("/login")
	browser.Get("/cart").AssertProp("cartQuantity", 4)
	admin.Get("/admin").AssertOK()
	browser, url = start()
	admin.Travel(2 * time.Minute)
	browser.Get(url).AssertForbidden().AssertGuest()
	admin.TravelBack()
	browser, url = start()
	browser.Get(url).AssertRedirect("/")
	admin.Travel(2 * time.Minute)
	browser.Get("/account").AssertOK()
	admin.Post("/admin/logout", nil).AssertGuest()
	browser.Get("/account").AssertForbidden().AssertGuest()
	admin.Post("/admin/login", credentials(owner.Email, "password")).AssertRedirect("/admin")
	browser, url = start()
	browser.Get(url).AssertRedirect("/")
	if _, err := db.Table("customers").WhereEq("id", customer.ID).Update(shop.Context(), db.Values{"access_version": customer.AccessVersion + 1}); err != nil {
		t.Fatal(err)
	}
	browser.Get("/account").AssertForbidden().AssertGuest()
	browser, url = start()
	browser.Get(url).AssertRedirect("/")
	if _, err := db.Table("customers").WhereEq("id", customer.ID).Update(shop.Context(), db.Values{"active": false}); err != nil {
		t.Fatal(err)
	}
	browser.Get("/account").AssertRedirect("/login").AssertGuest()
	admin.Post(path, nil).AssertNotFound()
}
