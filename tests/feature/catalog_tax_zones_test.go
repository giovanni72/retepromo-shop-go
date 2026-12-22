package feature_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/support/checkout"
	"app/support/customerfields"
	"app/support/fiscal"
	"app/tests"
)

func TestTaxZonesApplyToCheckoutAndPreserveOrderSnapshot(t *testing.T) {
	shop := tests.New(t)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	defaultRate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 22% · IT")
	destinationRate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 10% · IT")
	countryRate := catalogID(t, admin, "catalog_tax_rates", "name", "IVA 0% · IT")
	const taxes = "/admin/catalog/taxes"
	const methods = "/admin/catalog/checkout-methods"
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	currency := map[string]any{"country": "IT", "price_mode": "exclusive", "currency": "JPY"}
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, currency)).AssertUnprocessable()
	currency["currency"], currency["expected_currency"] = "USD", "EUR"
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, currency)).AssertRedirect(taxes)
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, currency)).AssertUnprocessable()
	admin.Get(taxes).AssertProp("settings.currency", "USD").AssertProp("currencyLocked", false)
	admin.PostJSON(taxes+"/classes", withFiscalRevision(t, admin, map[string]any{"name": "Classe regionale di test", "rate_id": defaultRate, "active": true})).AssertRedirect(taxes)
	classID := catalogID(t, admin, "catalog_tax_classes", "name", "Classe regionale di test")
	rule := fiscal.ZoneRule{ClassID: classID, RateID: destinationRate}
	zone := map[string]any{"name": "Area di test", "active": true, "countries": []string{" de ", "FR"}, "rules": []fiscal.ZoneRule{rule}}
	admin.NewBrowser().PostJSON(taxes+"/zones", zone).AssertStatus(401)
	admin.PostJSON(taxes+"/zones", withFiscalRevision(t, admin, zone)).AssertRedirect(taxes)
	zoneID := catalogID(t, admin, "catalog_tax_zones", "name", "Area di test")
	zonePath := fmt.Sprintf("%s/zones/%d", taxes, zoneID)
	admin.Get(taxes).AssertProp("zones.0.countries.0", "DE").AssertProp("zones.0.countries.1", "FR").
		AssertProp("zones.0.rules.0.class_id", classID).AssertProp("zones.0.rules.0.rate_id", destinationRate)
	conflict := map[string]any{"name": "Area incompatibile", "active": true, "countries": []string{"DE", "AT"}}
	admin.PostJSON(taxes+"/zones", withFiscalRevision(t, admin, conflict)).AssertUnprocessable().AssertJSONPath("errors.countries.0", "Paesi già assegnati a un’altra zona: DE.")
	conflict["countries"] = []string{"AT", "at"}
	admin.PostJSON(taxes+"/zones", withFiscalRevision(t, admin, conflict)).AssertUnprocessable()
	conflict["countries"] = []string{"XX"}
	admin.PostJSON(taxes+"/zones", withFiscalRevision(t, admin, conflict)).AssertUnprocessable()
	conflict["countries"], conflict["rules"] = []string{"AT"}, []fiscal.ZoneRule{rule, rule}
	admin.PostJSON(taxes+"/zones", withFiscalRevision(t, admin, conflict)).AssertUnprocessable()
	conflict["rules"] = []fiscal.ZoneRule{{ClassID: classID, RateID: 99999}}
	admin.PostJSON(taxes+"/zones", withFiscalRevision(t, admin, conflict)).AssertUnprocessable()
	admin.AssertDatabaseMissing("catalog_tax_zone_countries", db.Values{"country": "AT"})
	admin.DeleteJSON(fmt.Sprintf("%s/rates/%d", taxes, destinationRate), withFiscalRevision(t, admin, nil)).AssertUnprocessable()
	admin.PutJSON(fmt.Sprintf("%s/classes/%d", taxes, classID), withFiscalRevision(t, admin, map[string]any{"name": "Classe regionale di test", "rate_id": defaultRate, "active": false})).AssertUnprocessable()

	admin.PostJSON(taxes+"/rules", withFiscalRevision(t, admin, map[string]any{"class_id": classID, "rate_id": countryRate, "country": "FR"})).AssertRedirect(taxes)
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"DE", "FR"}, "order_receipt_enabled": true})).AssertRedirect(methods)
	coverage := admin.Get(taxes)
	de := fmt.Sprintf("coverage.%d", slices.Index(customerfields.Countries(), "DE"))
	fr := fmt.Sprintf("coverage.%d", slices.Index(customerfields.Countries(), "FR"))
	coverage.AssertProp(de+".enabled", true).AssertProp(de+".zone_id", zoneID).AssertProp(de+".zone_rules", 1).
		AssertProp(fr+".direct_rules", 1).AssertProp(fr+".zone_rules", 0)
	item := catalogProductData("merce-fiscale-regionale", "MERCE-FISCALE-REGIONALE")
	item["status"], item["price"], item["stock"], item["tax_class_id"] = "published", "20,00", 3, classID
	item["minimum_quantity"], item["packs"] = 1, 1
	item["currency"] = "EUR"
	admin.PostJSON(productsPath, item).AssertUnprocessable()
	item["currency"] = "USD"
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	currency["currency"], currency["expected_currency"] = "GBP", "USD"
	admin.PutJSON(taxes+"/settings", withFiscalRevision(t, admin, currency)).AssertUnprocessable()
	admin.Get(taxes).AssertProp("currencyLocked", true)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-fiscale-regionale")
	pdp := "/products/merce-fiscale-regionale"
	shop.Get(pdp).AssertProp("taxCountries", []string{"DE", "FR"})
	shop.Get(pdp+"?country=DE").AssertProp("tariff.zone_name", "Area di test").AssertProp("tariff.currency", "USD").
		AssertProp("storeCurrency", "USD").AssertProp("product.totals.tax", 200)
	shop.Get(pdp+"?country=FR").AssertProp("product.totals.tax", 0)
	shop.Get(pdp+"?country=AT").AssertProp("product.totals.tax", 440)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere DE", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "4", "threshold": "0", "countries": []string{"DE"}, "tax_class_id": classID})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Contrassegno zona", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "2", "threshold": "0", "tax_class_id": classID})).AssertRedirect(methods)
	ship := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere DE")
	pay := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno zona")
	customer := createVerifiedCustomer(t, shop, "zone@example.test", models.PrivateCustomer)
	browser := shop.ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "DE", "shipping_street": "Hauptstraße", "shipping_postal": "10115", "shipping_city": "Berlin"})
	if err != nil {
		t.Fatal(err)
	}
	browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1, "country": "DE"}).AssertRedirect("/cart?country=DE")
	saveCheckoutForAddress(t, browser, address)
	checkoutURL := fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, ship, pay)
	getToken := func(tax string) string {
		t.Helper()
		token := browser.Get(checkoutURL).AssertProp("quote.currency", "USD").AssertProp("quote.totals.tax", tax).Prop[string]("reviewToken")
		if token == "" {
			t.Fatal("manca il preventivo da confermare")
		}
		return token
	}
	token := getToken("260")
	zone["revision"], zone["active"] = 1, false
	admin.PutJSON(zonePath, withFiscalRevision(t, admin, zone)).AssertRedirect(taxes)
	shop.Get(pdp).AssertProp("taxCountries", []string{"FR"})
	admin.PutJSON(zonePath, withFiscalRevision(t, admin, zone)).AssertUnprocessable().AssertJSONPath("errors.revision.0", "La zona è cambiata. Riapri la modifica e riprova.")
	admin.Get(taxes).AssertProp(de+".zone_rules", 0).AssertProp(fr+".direct_rules", 1)
	browser.PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	browser.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 3})
	getToken("572")
	zone["revision"], zone["active"] = 2, true
	admin.PutJSON(zonePath, withFiscalRevision(t, admin, zone)).AssertRedirect(taxes)
	token = getToken("260")
	browser.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	orderID := catalogID(t, browser, "shop_orders", "customer_id", customer.ID)
	admin.DeleteJSON(zonePath, withFiscalRevision(t, admin, map[string]any{"revision": 2})).AssertUnprocessable()
	admin.DeleteJSON(zonePath, withFiscalRevision(t, admin, map[string]any{"revision": 3})).AssertRedirect(taxes)
	admin.AssertDatabaseMissing("catalog_tax_zone_countries", db.Values{"country": "DE"})
	admin.AssertDatabaseMissing("catalog_tax_zone_rules", db.Values{"zone_id": zoneID})
	browser.Get(fmt.Sprintf("/account/orders/%d", orderID)).AssertProp("order.snapshot.totals.gross", "2860").
		AssertProp("order.snapshot.currency", "USD").
		AssertProp("order.snapshot.lines.0.zone_name", "Area di test").
		AssertProp("order.snapshot.shipping.zone_name", "Area di test").AssertProp("order.snapshot.shipping.fee.tax", "40").
		AssertProp("order.snapshot.payment.zone_name", "Area di test").AssertProp("order.snapshot.payment.fee.tax", "20")
	browser.Get("/account/orders").AssertProp("orders.data.0.currency", "USD")
	admin.Get("/admin/orders").AssertProp("orders.data.0.currency", "USD")
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	sent := emails.Sent[mails.OrderReceipt]()
	if len(sent) != 1 || !strings.Contains(sent[0].Mailable.Build(shop.Context()).Text, "28,60 USD") {
		t.Fatal("il riepilogo deve mantenere la valuta dell’ordine")
	}
	shop.Get(pdp+"?country=DE").AssertProp("product.totals.tax", 440)
	shop.Get(pdp+"?country=FR").AssertProp("product.totals.tax", 0)
}
