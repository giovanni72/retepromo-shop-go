package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestNativeCouponEditorRetainsDraftAndEnforcesWriteAccess(t *testing.T) {
	admin := tests.NewAdmin(t)
	const path = "/admin/settings/coupons"
	admin.Get(path).AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	admin.Get(path+"/new").AssertInertia("Admin/Coupons/Editor").AssertProp("form.kind", "percent").
		AssertProp("form.currency", "EUR").AssertProp("canWrite", true)
	draft := url.Values{
		"code": {" promozione-15 "}, "kind": {"percent"}, "currency": {"EUR"}, "value": {"110,00"},
		"expires_on": {"2028-07-12"}, "usage_limit": {"1000000000"}, "active": {"true"},
	}
	admin.Post(path+"/new?status=active", draft).AssertUnprocessable().AssertProp("form.value", "110,00").
		AssertProp("issues.value.0", "Inserisci un importo positivo o una percentuale fino al 100%.")
	draft.Set("value", "15,00")
	created := admin.WithoutRedirects().Post(path+"/new?status=active", draft).AssertStatus(302)
	id := catalogID(t, admin, "shop_coupons", "code", "PROMOZIONE-15")
	editorPath := fmt.Sprintf("%s/%d", path, id)
	created.AssertRedirect(editorPath + "?status=active")
	admin.Get(editorPath+"?status=active").AssertInertia("Admin/Coupons/Editor").
		AssertProp("coupon.code", "PROMOZIONE-15").AssertProp("form.revision", 0).AssertProp("form.usage_limit", 1000000000).
		AssertProp("backPath", path+"?status=active")
	admin.Get(path+"?q=mozione&status=active").AssertInertia("Admin/Coupons/Index").AssertProp("coupons.total", 1)
	admin.Get(path+"?q=mozione&status=inactive").AssertProp("coupons.total", 0)
	admin.Post(path+"/new", draft).AssertUnprocessable().AssertProp("issues.code.0", "Esiste già un coupon con questo codice.")

	draft.Set("_method", "PUT")
	draft.Set("revision", "0")
	draft.Del("active")
	admin.Post(editorPath, draft).AssertRedirect(editorPath)
	draft.Set("code", "PROMOZIONE-SUPERATA")
	admin.Post(editorPath, draft).AssertStatus(409).AssertProp("form.code", "PROMOZIONE-SUPERATA").
		AssertProp("issues.revision.0", "Il coupon è cambiato. Ricarica e riprova.")
	admin.Get(editorPath).AssertProp("coupon.code", "PROMOZIONE-15").AssertProp("form.active", false)

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura coupon", "permissions": []string{"promotions.read"}}).
		AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Lettura coupon")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	limited := admin.NewBrowser().ActingAs(&reader)
	limited.Get(editorPath).AssertProp("canWrite", false)
	limited.Get(path + "/new").AssertForbidden()
	limited.Post(editorPath, draft).AssertForbidden()
	admin.Get(path + "/999999").AssertNotFound()
}

func TestRenamedCouponKeepsItsCartAndRequiresFreshCheckoutReview(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).
		AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Ritiro coupon", "kind": "pickup", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Bonifico coupon", "kind": "bank_transfer", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "bank_beneficiary": "Negozio Demo", "bank_iban": "IT60X0542811101000000123456"})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro coupon")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Bonifico coupon")
	product := catalogProductData("merce-coupon-nativo", "MERCE-COUPON")
	product["status"], product["price"], product["stock"] = "published", "30,00", 3
	product["minimum_quantity"], product["packs"] = 1, 1
	product["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "merce-coupon-nativo")
	const couponsPath = "/admin/settings/coupons"
	var coupon = url.Values{"code": {"PROMO10"}, "kind": {"percent"}, "currency": {"EUR"}, "value": {"10"}, "active": {"true"}}
	admin.WithoutRedirects().Post(couponsPath+"/new", coupon).AssertStatus(302)
	couponID := catalogID(t, admin, "shop_coupons", "code", "PROMO10")
	shop.PostJSON("/cart/items", map[string]any{"product_id": productID, "quantity": 1}).AssertRedirect("/cart?country=IT")
	cart := shop.Get("/cart")
	shop.PutJSON("/cart/coupon", map[string]any{"code": "PROMO10", "revision": cart.Prop[int64]("revision")}).
		AssertRedirect("/cart?country=IT")
	shop.AssertDatabaseHas("shop_carts", db.Values{"coupon_id": couponID, "coupon_code": "PROMO10"})
	shop.PostJSON("/checkout/guest-details", map[string]any{
		"kind": "private", "contact": map[string]string{"email": "coupon-checkout@example.test", "first_name": "Ada", "last_name": "Rossi"},
		"shipping": map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
	}).AssertRedirect("/checkout")
	checkoutURL := fmt.Sprintf("/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)
	oldReview := shop.Get(checkoutURL).AssertProp("quote.cart.coupon.code", "PROMO10").Prop[string]("reviewToken")
	coupon.Set("_method", "PUT")
	coupon.Set("revision", "0")
	coupon.Set("code", "PROMO20")
	coupon.Set("value", "20")
	editor := fmt.Sprintf("%s/%d", couponsPath, couponID)
	admin.Post(editor, coupon).AssertRedirect(editor)
	admin.WithoutRedirects().Post(couponsPath+"/new", url.Values{
		"code": {"PROMO10"}, "kind": {"percent"}, "currency": {"EUR"}, "value": {"5"}, "active": {"true"},
	}).AssertStatus(302)
	shop.Get("/cart").AssertProp("quote.coupon.id", couponID).AssertProp("quote.coupon.code", "PROMO20").
		AssertProp("quote.coupon.discount", "600")
	shop.PostJSON("/checkout/guest-orders", map[string]any{"review_token": oldReview, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0)
	updatedReview := shop.Get(checkoutURL).AssertProp("quote.cart.coupon.id", couponID).Prop[string]("reviewToken")
	receipt := shop.WithoutRedirects().PostJSON("/checkout/guest-orders", map[string]any{"review_token": updatedReview, "confirm": true}).AssertStatus(302)
	if !strings.HasPrefix(mustParseLink(t, receipt.Header.Get("Location")).Path, "/checkout/receipt/ORD-") {
		t.Fatal("il preventivo aggiornato non ha creato l’ordine")
	}
	shop.AssertDatabaseHas("shop_coupon_uses", db.Values{"coupon_id": couponID})
	admin.Get(editor).AssertProp("coupon.uses", 1)
	shop.AssertDatabaseMissing("shop_carts", db.Values{"coupon_id": couponID})
}
