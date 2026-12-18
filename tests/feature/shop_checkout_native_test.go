package feature_test

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestNativeGuestCheckoutRefreshesFieldsBeforeSaving(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const settings = "/admin/catalog/checkout-methods"
	admin.PutJSON(settings+"/settings", withFiscalRevision(t, admin, map[string]any{
		"countries": []string{"IT"}, "guest_enabled": true,
	})).AssertRedirect(settings)
	item := catalogProductData("merce-checkout-html", "MERCE-CHECKOUT-HTML")
	item["status"], item["stock"], item["minimum_quantity"], item["packs"] = "published", 6, 1, 1
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(http.StatusFound)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-checkout-html")
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/en/cart?country=IT")

	const page = "/en/checkout"
	checkout := shop.Get(page).AssertInertia("Shop/Cart/Checkout").AssertHeader("Cache-Control", "no-store")
	details := url.Values{
		"action":                         {"refresh"},
		"cart_revision":                  {strconv.FormatInt(checkout.Prop[int64]("cartRevision"), 10)},
		"kind":                           {"private"},
		"billing_same":                   {"true"},
		"contact[email]":                 {""},
		"contact[first_name]":            {"Ada"},
		"contact[last_name]":             {"Rossi"},
		"shipping[recipient_first_name]": {"Ada"},
		"shipping[recipient_last_name]":  {"Rossi"},
		"shipping[phone]":                {"+390612345678"},
		"shipping[shipping_country]":     {"IT"},
		"shipping[shipping_street]":      {"Via Roma"},
		"shipping[shipping_number]":      {"12"},
		"shipping[shipping_city]":        {"Roma"},
		"shipping[shipping_postal]":      {"00100"},
		"shipping[shipping_region]":      {"RM"},
		"shipping[delivery_notes]":       {"Lasciare alla portineria"},
	}
	shop.Post(page, details).AssertOK().AssertInertia("Shop/Cart/Checkout").
		AssertProp("details.contact.first_name", "Ada").AssertProp("details.shipping.shipping_street", "Via Roma").
		AssertProp("details.billing_same", true).AssertPropMissing("reviewToken")
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)

	details.Set("action", "address")
	details.Set("address_id", "1")
	shop.Post(page, details).AssertStatus(http.StatusForbidden)
	details.Del("address_id")
	details.Set("action", "continue")
	shop.Post(page, details).AssertUnprocessable().AssertInertia("Shop/Cart/Checkout").
		AssertProp("detailsErrors", map[string]string{"contact.email": "This field is required."}).
		AssertProp("details.shipping.delivery_notes", "Lasciare alla portineria").AssertPropMissing("reviewToken")
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)

	details.Set("contact[email]", "checkout-html@example.test")
	shop.WithoutRedirects().Post(page, details).AssertStatus(http.StatusSeeOther).AssertRedirect(page)
	shop.Get(page).AssertProp("detailsSaved", true).AssertProp("details.contact.email", "checkout-html@example.test").
		AssertProp("details.shipping.delivery_notes", "Lasciare alla portineria")
	shop.AssertDatabaseCount("shop_checkout_drafts", 1)
}

func TestGuestReturnsToCheckoutAfterSigningIn(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const settings = "/admin/catalog/checkout-methods"
	admin.PutJSON(settings+"/settings", withFiscalRevision(t, admin, map[string]any{
		"countries": []string{"IT"}, "guest_enabled": true,
	})).AssertRedirect(settings)
	item := catalogProductData("merce-accesso", "MERCE-ACCESSO")
	item["status"], item["stock"], item["minimum_quantity"], item["packs"] = "published", 6, 1, 1
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(http.StatusFound)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-accesso")
	const password = "checkout-test-password!"
	digest, err := hash.Make(shop.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	customer := models.Customer{FirstName: "Ada", LastName: "Rossi", Email: "checkout-login@example.test", Password: digest, EmailVerifiedAt: new(time.Now())}
	if err := model.Create(shop.Context(), &customer); err != nil {
		t.Fatal(err)
	}
	shop.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/cart?country=IT")
	shop.Get("/checkout?country=IT").AssertOK().AssertProp("signedIn", false)
	shop.Post("/login", credentials(customer.Email, password)).AssertRedirect("/checkout?country=IT")
	shop.Get("/checkout?country=IT").AssertOK().AssertProp("signedIn", true)
}
