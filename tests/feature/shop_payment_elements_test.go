package feature_test

import (
	"context"
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/tests"
)

func TestCheckoutElementsSecretsAreScopedAndHostedAttemptsKeepTheirMode(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	gateway := &elementsTestGateway{onlineGateway: onlineGateway{sessions: map[string]paymentgateways.Session{}}}
	for _, client := range []*laraveltest.Client{shop, admin} {
		services.From(client.Context()).PaymentGateways["stripe"] = gateway
	}
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Ritiro IT", "kind": "pickup", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro IT")
	payment := catalogID(t, admin, "shop_checkout_methods", "provider_id", "stripe")
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, payment), withMethodRevisions(t, admin, map[string]any{
		"name": "Carta", "kind": "online_checkout", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	product := catalogProductData("merce-elements", "MERCE-ELEMENTS")
	product["status"], product["price"], product["stock"] = "published", "12,20", 5
	product["minimum_quantity"], product["packs"] = 1, 1
	product["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, product).AssertStatus(302)
	productID := catalogID(t, admin, "catalog_products", "slug", "merce-elements")

	customer := createVerifiedCustomer(t, shop, "elements-account@example.test", models.PrivateCustomer)
	account := shop.NewBrowser().ActingAs(&customer)
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer.ID, "label": "Casa", "shipping_country": "IT"})
	if err != nil {
		t.Fatal(err)
	}
	placeAccount := func() string {
		t.Helper()
		account.PostJSON("/cart/items", map[string]any{"product_id": productID, "quantity": 1}).AssertRedirect("/cart?country=IT")
		saveCheckoutForAddress(t, account, address)
		quote := account.Get(fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shipping, payment)).Prop[string]("reviewToken")
		order := account.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": quote, "confirm": true}).AssertStatus(302)
		return mustParseLink(t, order.Header.Get("Location")).Path
	}
	hosted := placeAccount()
	gateway.key = "pk_test_checkout_fixture"
	hostedStart := account.WithoutRedirects().PostJSON(hosted+"/payment", nil).AssertStatus(302)
	hostedStart.AssertHeader("Location", "https://checkout.stripe.com/c/pay/cs_test_1")
	account.Get(hosted + "/payment").AssertNotFound()
	if gateway.charge.Presentation != "" || gateway.charge.Email != "" {
		t.Fatal("il tentativo ospitato ha cambiato modalità dopo aver abilitato Elements")
	}
	embedded := placeAccount()
	embeddedPath := embedded + "/payment"
	account.PostJSON(embeddedPath, nil).AssertRedirect(embeddedPath)
	account.Get(embeddedPath).AssertInertia("Shop/Orders/Payment").AssertProp("elementsKey", gateway.key).
		AssertProp("amount", "1220").AssertPropMissing("client_secret").AssertDontSee(elementsTestSecret).
		AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer")
	if gateway.creates != 1 {
		t.Fatal("aprire la pagina Elements ha creato una sessione")
	}
	another := createVerifiedCustomer(t, shop, "other-elements-account@example.test", models.PrivateCustomer)
	account.NewBrowser().ActingAs(&another).PostJSON(embeddedPath+"/session", map[string]any{"revision": 0}).AssertNotFound()
	account.PostJSON(embeddedPath+"/session", map[string]any{}).AssertUnprocessable()
	account.PostJSON(embeddedPath+"/session", map[string]any{"revision": 10}).AssertOK().AssertDontSee(elementsTestSecret)
	account.PostJSON(embeddedPath+"/session", map[string]any{"revision": 0}).AssertOK().
		AssertJSONPath("client_secret", elementsTestSecret).AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer")
	account.PostJSON(embeddedPath+"/session", map[string]any{"revision": 0}).AssertOK().AssertJSONPath("client_secret", elementsTestSecret)
	if gateway.creates != 2 || gateway.charge.Presentation != paymentgateways.ElementsPresentation || gateway.charge.Email != customer.Email {
		t.Fatal("attesa una sola sessione Elements con l’email dello snapshot")
	}
	gateway.mismatch = true
	account.PostJSON(embeddedPath+"/session", map[string]any{"revision": 0}).AssertStatus(503).AssertDontSee(elementsTestSecret)
	gateway.mismatch = false
	pending := gateway.sessions["cs_test_2"]
	pending.State, pending.Intent = paymentgateways.Paid, "pi_elements"
	gateway.sessions[pending.ID] = pending
	shop.WithHeader("Stripe-Signature", "fixture-signed").PostJSON("/api/payments/stripe/webhook",
		paymentgateways.Event{ID: "evt_elements", Reference: pending.Reference, SessionID: pending.ID}).AssertNoContent()
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	account.Get(embedded).AssertProp("order.payment_status", "paid").AssertDontSee(elementsTestSecret)
	account.PostJSON(embeddedPath+"/session", map[string]any{"revision": 0}).AssertOK().AssertDontSee(elementsTestSecret)

	guest := shop.NewBrowser()
	guest.PostJSON("/en/cart/items", map[string]any{"product_id": productID, "quantity": 1}).AssertRedirect("/en/cart?country=IT")
	details := checkout.Details{Kind: "private",
		Contact: map[string]string{"email": "elements-guest@example.test", "first_name": "Ada", "last_name": "Rossi"},
		Shipping: map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"},
	}
	guest.PostJSON("/en/checkout/guest-details", details).AssertRedirect("/en/checkout")
	token := guest.Get(fmt.Sprintf("/en/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)).Prop[string]("reviewToken")
	response := guest.WithoutRedirects().PostJSON("/en/checkout/guest-orders", map[string]any{"review_token": token, "confirm": true}).AssertStatus(302)
	guestPath := mustParseLink(t, response.Header.Get("Location")).Path + "/payment"
	guest.Post(guestPath, url.Values{}).AssertRedirect(guestPath)
	guest.Get(guestPath).AssertInertia("Shop/Orders/Payment").AssertProp("storeLocale", "en").AssertProp("guest", true)
	guest.NewBrowser().PostJSON(guestPath+"/session", map[string]any{"revision": 0}).AssertNotFound()
	guest.PostJSON(guestPath+"/session", map[string]any{"revision": 0}).AssertOK().AssertJSONPath("client_secret", elementsTestSecret)
	shop.AssertDatabaseCount("shop_payment_attempts", 3)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": productID, "stock": 2})
}

const elementsTestSecret = "cs_test_checkout_fixture_secret"

type elementsTestGateway struct {
	onlineGateway
	key      string
	mismatch bool
}

func (g *elementsTestGateway) ElementsKey() string { return g.key }

func (g *elementsTestGateway) Create(ctx context.Context, charge paymentgateways.Charge) (paymentgateways.Session, error) {
	session, err := g.onlineGateway.Create(ctx, charge)
	if err == nil && charge.Presentation == paymentgateways.ElementsPresentation {
		session.Presentation, session.URL = charge.Presentation, ""
		g.sessions[session.ID] = session
	}
	return session, err
}

func (g *elementsTestGateway) InspectElements(ctx context.Context, id string) (paymentgateways.Session, string, error) {
	session, err := g.Inspect(ctx, id)
	if g.mismatch {
		session.Cents++
	}
	return session, elementsTestSecret, err
}
