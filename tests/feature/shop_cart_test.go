package feature_test

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/support/cart"
	"app/tests"
)

func TestShopCartAcceptsNativeForms(t *testing.T) {
	checkShopCartAcceptsNativeForms(t, tests.New(t))
}

func TestShopCartAcceptsNativeFormsLostCommit(t *testing.T) {
	shop := commercialFixture(t, &lostReply{prefix: "commit-target", commitOn: "update shop_carts set revision", everyCommit: true})
	checkShopCartAcceptsNativeForms(t, shop)
}
func checkShopCartAcceptsNativeForms(t *testing.T, shop *laraveltest.Client) {
	t.Helper()
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	data := catalogProductData("merce-carrello-html", "MERCE-CARRELLO-HTML")
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["status"], data["price"], data["stock"], data["minimum_quantity"], data["packs"] = "published", "12,20", 9, 1, 1
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-carrello-html")
	admin.PostJSON("/admin/catalog/coupons", map[string]any{
		"code": "CARRELLO", "kind": "percent", "value": "10", "active": true,
	}).AssertRedirect("/admin/catalog/coupons")

	doc := map[string]any{"country": "IT", "quantity": 2, "unit_gross": "1220", "currency": "EUR"}
	checkDocument(t, "simple", shop.PostJSON("/en/products/merce-carrello-html/quote.pdf", doc).AssertDownload("quote.pdf").AssertHeader("Content-Type", "application/pdf").Body)
	doc["unit_gross"] = "1"
	shop.PostJSON("/en/products/merce-carrello-html/quote.pdf", doc).AssertStatus(409)
	shop.Get("/cart").AssertProp("quote.lines", []any{})
	const cartPath = "/en/cart?country=IT"
	shop.Post("/en/cart/items", url.Values{
		"product_id": {strconv.FormatInt(product, 10)}, "variant_id": {"0"}, "quantity": {"2"}, "country": {"IT"},
	}).AssertRedirect(cartPath)
	shop.Get("/en/products/merce-carrello-html?quantity=10").AssertProp("quantityLimits.0", 7).AssertProp("selection.quantity", 7)
	item := catalogID(t, shop, "shop_cart_items", "product_id", product)
	itemPath := fmt.Sprintf("/en/cart/items/%d", item)
	shop.Post(itemPath, url.Values{
		"_method": {"PUT"}, "revision": {"1"}, "quantity": {"3"}, "country": {"IT"},
	}).AssertRedirect(cartPath)
	shop.Get(cartPath).AssertProp("quote.lines.0.quantity", 3)

	shop.NewBrowser().Post(itemPath, url.Values{"_method": {"DELETE"}, "revision": {"2"}}).AssertNotFound()
	shop.Post("/en/cart/coupon", url.Values{
		"_method": {"PUT"}, "revision": {"2"}, "country": {"IT"}, "code": {"CARRELLO"},
	}).AssertRedirect(cartPath)
	version := shop.Get(cartPath).AssertProp("quote.coupon.code", "CARRELLO").Prop[string]("documentVersion")
	cartPDF := map[string]any{"country": "IT", "version": version, "currency": "EUR"}
	checkDocument(t, "cart", shop.PostJSON("/en/cart/document", cartPDF).AssertDownload("cart.pdf").Body)
	shop.NewBrowser().PostJSON("/en/cart/document", cartPDF).AssertStatus(409)
	shop.Post("/en/cart/coupon", url.Values{
		"_method": {"PUT"}, "revision": {"3"}, "country": {"IT"},
	}).AssertRedirect(cartPath)
	shop.Get(cartPath).AssertProp("quote.coupon", nil)
	shop.PostJSON("/en/cart/document", cartPDF).AssertStatus(409)
	shop.Post(itemPath, url.Values{
		"_method": {"DELETE"}, "revision": {"4"}, "country": {"IT"},
	}).AssertRedirect(cartPath)
	shop.Get(cartPath).AssertProp("quote.lines", []any{})
}

func TestShopCartValidatesQuantitiesRepricesAndMergesOnLogin(t *testing.T) {
	checkCartMerge(t, tests.New(t))
}

func TestShopCartMergeLostCommit(t *testing.T) {
	checkCartMerge(t, commercialShop(t, "delete from shop_carts where"))
}

func checkCartMerge(t *testing.T, shop *laraveltest.Client) {
	t.Helper()
	admin := tests.AdminOnSharedDatabase(t, shop)
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	data := catalogProductData("tazza-carrello", "TAZZA-CARRELLO")
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["status"], data["price"], data["stock"], data["minimum_quantity"], data["packs"] = "published", "12,20", 9, 5, 3
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "tazza-carrello")
	const cartPath = "/cart?country=IT"
	shop.Get("/cart").AssertProp("quote.lines", []any{})
	add := map[string]any{"product_id": product, "quantity": 5, "price_cents": 1}
	shop.PostJSON("/cart/items", add).AssertUnprocessable()
	add["variant_id"], add["quantity"] = 99999, 6
	shop.PostJSON("/cart/items", add).AssertUnprocessable()
	delete(add, "variant_id")
	shop.PostJSON("/cart/items", add).AssertRedirect(cartPath)
	shop.Get(cartPath).AssertInertia("Shop/Cart/Index").AssertProp("revision", 1).
		AssertProp("quote.lines.0.minimum_quantity", 5).AssertProp("quote.lines.0.first_quantity", 6).
		AssertProp("quote.lines.0.packs", 3).AssertProp("quote.lines.0.maximum_quantity", 9).
		AssertProp("quote.lines.0.quantity", 6).AssertProp("quote.totals.tax", "1320").AssertProp("quote.totals.gross", "7320").
		AssertPropMissing("quote.changed_price_ids")
	shop.PostJSON("/cart/items", add).AssertUnprocessable()
	add["quantity"] = 3
	shop.PostJSON("/cart/items", add).AssertUnprocessable().AssertInvalid("quantity")
	shop.Get(cartPath).AssertProp("revision", 1).AssertProp("quote.lines.0.quantity", 6)
	item := catalogID(t, shop, "shop_cart_items", "product_id", product)
	itemURL := fmt.Sprintf("/cart/items/%d", item)
	for _, invalid := range []int{3, 7, 12} {
		shop.PutJSON(itemURL, map[string]any{"quantity": invalid, "revision": 1}).AssertUnprocessable().AssertInvalid("quantity")
	}
	shop.Get(cartPath).AssertProp("revision", 1).AssertProp("quote.lines.0.quantity", 6)
	shop.PutJSON(itemURL, map[string]any{"quantity": 9, "revision": 1}).AssertRedirect(cartPath)
	stranger := shop.NewBrowser()
	stranger.PutJSON(itemURL, map[string]any{"quantity": 6, "revision": 2}).AssertNotFound()
	shop.PutJSON(itemURL, map[string]any{"quantity": 6, "revision": 1}).AssertUnprocessable()
	shop.PutJSON(itemURL, map[string]any{"quantity": 6, "revision": 2}).AssertRedirect(cartPath)
	password := "cart-test-password!"
	digest, err := hash.Make(shop.Context(), password)
	if err != nil {
		t.Fatal(err)
	}
	customer := models.Customer{FirstName: "Ada", LastName: "Rossi", Email: "cart@example.test", Password: digest}
	if err := model.Create(shop.Context(), &customer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"price_cents": 610, "stock": 3}); err != nil {
		t.Fatal(err)
	}
	shop.Post("/login", credentials(customer.Email, password)).AssertRedirect("/account")
	shop.Get(cartPath).AssertCookieExpired(cart.GuestCookieName).AssertProp("quote.lines.0.quantity", 6).
		AssertProp("quote.lines.0.maximum_quantity", 0).AssertProp("quote.lines.0.issue", "La quantità supera la giacenza disponibile.").
		AssertProp("quote.lines.0.totals.gross", "3660").AssertProp("quote.totals.gross", "0").
		AssertProp("quote.changed_price_ids", []int64{item}).AssertPropMissing("quote.lines.0.price_observation")
	shop.NewBrowser().ActingAs(&customer).Get(cartPath).AssertProp("quote.changed_price_ids", []int64{item})
	shop.PutJSON(itemURL, map[string]any{"quantity": 6, "revision": 1}).AssertUnprocessable()
	shop.Get("/en/cart?view=minicart").AssertJSONPath("quote.changed_price_ids", []int64{item})
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"stock": 9}); err != nil {
		t.Fatal(err)
	}
	shop.PutJSON(itemURL, map[string]any{"quantity": 6, "revision": 1}).AssertRedirect(cartPath)
	shop.Get(cartPath).AssertPropMissing("quote.changed_price_ids").AssertProp("quote.totals.gross", "3660")

	const taxes = "/admin/catalog/taxes"
	admin.PostJSON(taxes+"/rates", withFiscalRevision(t, admin, map[string]any{"name": "Aliquota destinazione test", "percentage": "10", "active": true})).AssertRedirect(taxes)
	rate := catalogID(t, admin, "catalog_tax_rates", "name", "Aliquota destinazione test")
	admin.PostJSON(taxes+"/rules", withFiscalRevision(t, admin, map[string]any{"class_id": data["tax_class_id"], "rate_id": rate, "country": "DE"})).AssertRedirect(taxes)
	const germanCart = "/cart?country=DE"
	shop.Get(germanCart).AssertProp("quote.changed_price_ids", []int64{item}).
		AssertProp("quote.totals.tax", "333").AssertProp("quote.totals.gross", "3660")
	if _, err := db.Table("shop_cart_items").WhereEq("id", item).Update(shop.Context(), db.Values{"price_observation": nil}); err != nil {
		t.Fatal(err)
	}
	shop.Get(germanCart).AssertPropMissing("quote.changed_price_ids").AssertProp("quote.totals.tax", "333")
	shop.PutJSON(itemURL, map[string]any{"quantity": 6, "revision": 2, "country": "DE"}).AssertRedirect(germanCart)
	shop.Get(germanCart).AssertPropMissing("quote.changed_price_ids")
	shop.Get(cartPath).AssertProp("quote.changed_price_ids", []int64{item})
	shop.DeleteJSON(itemURL, map[string]any{"revision": 3}).AssertRedirect(cartPath)
	shop.Get(cartPath).AssertProp("quote.lines", []any{})
}

func TestCouponLimitOnlyCountsRejectedCodesPerCart(t *testing.T) {
	shop := tests.New(t, laraveltest.Env(map[string]string{"CACHE_STORE": "database"})).FreezeSecond()
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	data := catalogProductData("merce-coupon", "MERCE-COUPON")
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["status"], data["price"], data["stock"] = "published", "12,20", 9
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-coupon")
	admin.PostJSON("/admin/catalog/coupons", map[string]any{"code": "VALIDO", "kind": "percent", "value": "10", "active": true}).AssertRedirect("/admin/catalog/coupons")
	item := map[string]any{"product_id": product, "quantity": 2}
	shop.PostJSON("/cart/items", item).AssertRedirect("/cart?country=IT")
	const path = "/cart/coupon"
	shop.PutJSON(path, map[string]any{"revision": 0, "code": "ERRATO"}).AssertUnprocessable().AssertJSONPath("errors.revision.0", "Il carrello è cambiato. Ricaricalo e riprova.")
	for range 4 {
		shop.PutJSON(path, map[string]any{"revision": 1, "code": "ERRATO"}).AssertUnprocessable().AssertJSONPath("errors.code.0", "Il coupon non è disponibile.")
	}
	shop.PutJSON(path, map[string]any{"revision": 1, "code": "VALIDO"}).AssertRedirect("/cart?country=IT")
	shop.PutJSON(path, map[string]any{"revision": 2, "code": "!"}).AssertUnprocessable().AssertJSONPath("errors.code.0", "Inserisci un codice coupon valido.")
	shop.PutJSON(path, map[string]any{"revision": 2, "code": "ERRATO"}).AssertUnprocessable().AssertJSONPath("errors.code.0", "Troppi codici errati. Riprova tra 12 secondi.")
	shop.PutJSON("/en/cart/coupon", map[string]any{"revision": 2, "code": "ERRATO"}).AssertUnprocessable().
		AssertJSONPath("errors.code.0", "Too many invalid codes. Try again in 12 seconds.")
	shop.PutJSON(path, map[string]any{"revision": 2, "code": ""}).AssertRedirect("/cart?country=IT")
	other := shop.NewBrowser()
	other.PostJSON("/cart/items", item).AssertRedirect("/cart?country=IT")
	other.PutJSON(path, map[string]any{"revision": 1, "code": "VALIDO"}).AssertRedirect("/cart?country=IT")
	shop.Travel(time.Minute)
	shop.PutJSON(path, map[string]any{"revision": 3, "code": "VALIDO"}).AssertRedirect("/cart?country=IT")
}
