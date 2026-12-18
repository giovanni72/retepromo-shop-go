package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAdminOrderDraftNativeEditingPreservesUnsavedInput(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const drafts = "/admin/orders/drafts"
	product := catalogProductData("articolo-bozza-nativa", "BOZZA-HTML")
	product["status"], product["price"], product["stock"] = "published", "12,20", 6
	product["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "articolo-bozza-nativa")
	customer := createVerifiedCustomer(t, shop, "admin-native@example.test", models.PrivateCustomer)
	path := admin.WithoutRedirects().Post(drafts, url.Values{}).AssertStatus(302).Header.Get("Location")
	form := url.Values{
		"_method":                              {"PUT"},
		"native":                               {"true"},
		"revision":                             {"0"},
		"details[locale]":                      {"en"},
		"details[customer][kind]":              {"private"},
		"details[customer][contact][email]":    {"unsaved@example.test"},
		"details[customer][billing_same]":      {"true"},
		"details[customer][invoice_requested]": {"true"},
		"details[shipping_fee]":                {"2,00"},
		"item_search":                          {"BOZZA-HTML"},
	}
	form.Set("action", "items")
	admin.Post(path, form).AssertOK().AssertInertia("Admin/Orders/Editor").
		AssertProp("itemsFound.0.product_id", productID).
		AssertProp("draft.details.locale", "en").
		AssertProp("draft.details.customer.contact.email", "unsaved@example.test")
	form.Set("action", fmt.Sprintf("add:%d:0", productID))
	admin.Post(path, form).AssertOK().
		AssertProp("draft.details.lines.0.product_id", productID).
		AssertProp("draft.details.lines.0.quantity", 2).
		AssertProp("lineLooks.0.product_id", productID).
		AssertProp("draft.details.customer.billing_same", true)
	admin.Get(path).AssertProp("draft.revision", 0).AssertProp("draft.details.lines", []any{})
	shop.AssertDatabaseCount("shop_orders", 0).
		AssertDatabaseHas("catalog_products", db.Values{"id": productID, "stock": 6})
	form.Set("action", "customers")
	form.Set("customer_search", "admin-native")
	form.Set("details[lines][0][product_id]", strconv.FormatInt(productID, 10))
	form.Set("details[lines][0][variant_id]", "0")
	form.Set("details[lines][0][quantity]", "2")
	form.Set("details[lines][0][price]", "7,50")
	admin.Post(path, form).AssertOK().AssertProp("customersFound.0.id", customer.ID).
		AssertProp("draft.details.lines.0.price", "7,50")
	form.Set("action", fmt.Sprintf("customer:%d", customer.ID))
	admin.Post(path, form).AssertOK().AssertProp("draft.details.customer.contact.email", customer.Email).
		AssertProp("draft.details.lines.0.quantity", 2)
	form.Set("action", "remove:0")
	admin.Post(path, form).AssertOK().AssertProp("draft.details.lines", []any{})
	form.Del("action")
	form.Set("section", "methods")
	form.Set("details[lines][0][price]", "invalid")
	admin.Post(path, form).AssertUnprocessable().AssertProp("draft.details.lines.0.price", "invalid").
		AssertProp("previewIssues", map[string][]string{"details.lines.0.price": {"Inserisci un importo valido."}})
	form.Set("details[lines][0][price]", "7,50")
	admin.Post(path, form).AssertRedirect(path + "?section=methods")
	admin.Get(path).AssertProp("draft.revision", 1).AssertProp("draft.details.locale", "en").AssertProp("draft.details.lines.0.price", "7,50")
	form.Set("action", "refresh")
	admin.Post(path, form).AssertUnprocessable().AssertProp("stale", true).AssertProp("draft.revision", 0)
}
