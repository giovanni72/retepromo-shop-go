package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
	"app/tests"
)

func TestEnglishCheckoutKeepsGuestCartAndPaymentReturn(t *testing.T) {
	t.Run("regular", func(t *testing.T) { checkEnglishCheckoutKeepsGuestCartAndPaymentReturn(t, tests.New(t)) })
	t.Run("lost_commit", func(t *testing.T) {
		checkEnglishCheckoutKeepsGuestCartAndPaymentReturn(t, commercialShop(t, "insert into shop_orders "))
	})
}

func checkEnglishCheckoutKeepsGuestCartAndPaymentReturn(t *testing.T, shop *laraveltest.Client) {
	t.Helper()
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	gateway := &onlineGateway{sessions: map[string]paymentgateways.Session{}, localized: true}
	services.From(admin.Context()).PaymentGateways["stripe"] = gateway
	services.From(shop.Context()).PaymentGateways["stripe"] = gateway
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"},
		"guest_enabled": true, "order_receipt_enabled": true})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Ritiro", "name_en": "Collection", "kind": "pickup", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Ritiro")
	payment := catalogID(t, admin, "shop_checkout_methods", "provider_id", "stripe")
	admin.PutJSON(fmt.Sprintf("%s/%d", methods, payment), withMethodRevisions(t, admin, map[string]any{"name": "Carta", "name_en": "Card",
		"instructions_en": "Use a debit or credit card.", "kind": "online_checkout", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,en,fr", "primary": "it", "italian": true, "english": true, "revision": 0}).AssertRedirect(presentationPath)
	v, err := db.Table("shop_checkout_methods").WhereEq("id", shipping).SelectRaw("xmin::text").First[string](admin.Context())
	if err != nil {
		t.Fatal(err)
	}
	admin.PutJSON("/admin/settings/translations/entries", map[string]any{"locale": "fr", "kind": "shipping", "id": shipping, "version": v, "name": "Retrait"}).AssertRedirect("/admin/settings/translations/entries?kind=shipping&locale=fr&page=0&search=")
	data := catalogProductData("merce-checkout-inglese", "MERCE-CHECKOUT-EN")
	data["status"], data["price"], data["stock"] = "published", "12,20", 5
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	data["translations"] = map[string]any{"fr": map[string]string{"name": "Sac"}}
	data["english"] = map[string]any{"name": "Canvas bag"}
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", data["slug"])
	shop.Get("/en/checkout").AssertRedirect("/en/cart")
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/en/cart?country=IT")
	shop.Get("/cart").AssertProp("quote.lines.0.quantity", 2)
	shop.Get("/en/cart").AssertProp("storeLocale", "en").AssertProp("quote.lines.0.name_en", "Canvas bag")
	shop.Get("/en/checkout").AssertPropMissing("reviewError").AssertPropMissing("reviewToken")
	shop.PostJSON("/en/checkout/guest-details", map[string]any{"kind": "private"}).AssertUnprocessable().
		AssertSee("This field is required.")
	details := checkout.Details{
		Kind: "private",
		Contact: map[string]string{
			"email": "guest-checkout-en@example.test", "first_name": "Ada", "last_name": "Rossi",
		},
		Shipping: map[string]string{
			"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12",
			"shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM",
		},
	}
	shop.PostJSON("/en/checkout/guest-details", details).AssertRedirect("/en/checkout")
	preview := fmt.Sprintf("/en/checkout?country=IT&shipping=%d&payment=%d", shipping, payment)
	shop.Get(preview).AssertHeader("Cache-Control", "no-store").
		AssertProp("quote.shipping.0.name_en", "Collection").AssertProp("quote.payment.0.instructions_en", "Use a debit or credit card.").
		Prop[string]("reviewToken")
	token := shop.Get(strings.Replace(preview, "/en/", "/fr/", 1)).AssertProp("quote.shipping.0.name", "Retrait").AssertProp("quote.cart.lines.0.name", "Sac").Prop[string]("reviewToken")
	if token == "" {
		t.Fatal("manca il preventivo in inglese")
	}
	input := map[string]any{"review_token": token, "confirm": true}
	shop.NewBrowser().PostJSON("/en/checkout/guest-orders", input).AssertNotFound()
	response := shop.WithoutRedirects().PostJSON("/en/checkout/guest-orders", input).AssertStatus(302)
	receipt := mustParseLink(t, response.Header.Get("Location")).Path
	if !strings.HasPrefix(receipt, "/en/checkout/receipt/ORD-") {
		t.Fatalf("destinazione della conferma: %q", receipt)
	}
	shop.PostJSON("/en/checkout/guest-orders", input).AssertRedirect(receipt)
	shop.Get(receipt).AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertProp("storeLocale", "en").
		AssertProp("order.snapshot.locale", "en").AssertProp("order.snapshot.lines.0.name_en", "Canvas bag").
		AssertProp("order.snapshot.payment.name_en", "Card")
	shop.Get(strings.TrimPrefix(receipt, "/en")).AssertProp("storeLocale", "it")
	shop.NewBrowser().Get(receipt).AssertNotFound()
	statusPath := receipt + "/payment-status"
	shop.NewBrowser().GetJSON(statusPath).AssertNotFound()
	shop.GetJSON(statusPath).AssertHeader("Content-Language", "en").AssertHeader("Cache-Control", "no-store").
		AssertJSONPath("attempt", "creating")
	shop.AssertDatabaseCount("shop_orders", 1)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 3})
	gateway.loseCreateResponse = true
	shop.PostJSON(receipt+"/payment", nil).AssertUnprocessable()
	firstCharge := gateway.charge
	shop.Travel(2 * time.Minute)
	shop.WithoutRedirects().PostJSON(strings.TrimPrefix(receipt, "/en")+"/payment", nil).AssertStatus(302).
		AssertHeader("Location", "https://checkout.stripe.com/c/pay/cs_test_1")
	if gateway.creates != 1 || gateway.charge != firstCharge || gateway.charge.Locale != "en" ||
		!strings.HasSuffix(gateway.charge.ReturnURL, receipt) || !strings.HasPrefix(gateway.charge.Label, "Order ORD-") {
		t.Fatalf("ritorno del pagamento: %+v", gateway.charge)
	}
	session := gateway.sessions["cs_test_1"]
	session.State, session.Intent = paymentgateways.Paid, "pi_english_checkout"
	gateway.sessions[session.ID] = session
	shop.WithHeader("Stripe-Signature", "fixture-signed").PostJSON("/api/payments/stripe/webhook",
		paymentgateways.Event{ID: "event_english_paid", SessionID: session.ID, Reference: session.Reference}).AssertNoContent()
	if err := checkout.RunOnlinePayments(shop.Context()); err != nil {
		t.Fatal(err)
	}
	shop.Get(receipt).AssertProp("order.payment_status", "paid")
	shop.GetJSON(statusPath).AssertJSONPath("attempt", "paid")
	// The worker must honour the language recorded before English was disabled.
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it", "primary": "it", "italian": true, "revision": 1}).AssertRedirect(presentationPath)
	if err := checkout.SendReceipts(shop.Context()); err != nil {
		t.Fatal(err)
	}
	sent := emails.Sent[mails.OrderReceipt]()
	if len(sent) != 1 || sent[0].Mailable.Locale != "en" || sent[0].Mailable.PaymentName != "Card" ||
		len(sent[0].Mailable.Items) != 1 || sent[0].Mailable.Items[0].Name != "Canvas bag" {
		t.Fatal("attesa una conferma in inglese con il metodo di pagamento e il prodotto tradotti")
	}
	admin.PutJSON(presentationPath+"/languages", map[string]any{"primary": "en", "english": true, "italian": true, "revision": 2}).
		AssertRedirect(presentationPath)
	canonical := strings.TrimPrefix(receipt, "/en")
	shop.WithoutRedirects().Get(receipt).AssertStatus(301).AssertRedirect(canonical)
	shop.Get(canonical).AssertProp("storeLocale", "en").AssertProp("order.payment_status", "paid")
}

func TestEnglishCheckoutReturnsFromEmailVerification(t *testing.T) {
	shop := tests.New(t)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	operator := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&operator)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": false})).AssertRedirect(methods)
	data := catalogProductData("registrazione-checkout-inglese", "REG-CHECKOUT-EN")
	data["status"], data["stock"] = "published", 8
	data["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", data["slug"])
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/en/cart?country=IT")
	const destination = "/en/checkout?country=IT"
	shop.Get(destination).AssertRedirect("/en/login")
	shop.Get("/en/login").AssertInertia("Shop/Auth/Login").AssertProp("storeLocale", "en")
	shop.PostJSON("/en/checkout/guest-details", nil).AssertForbidden()
	const email = "checkout-en@example.test"
	const password = "A-password-for-the-customer"
	registration := url.Values{
		"email": {email}, "password": {password}, "password_confirmation": {password},
		"first_name": {"Ada"}, "last_name": {"Rossi"},
	}
	shop.Post("/en/register", registration).AssertRedirect("/en/verify-email").AssertAuthenticated()
	shop.Get("/checkout?country=IT").AssertRedirect("/verify-email")
	shop.GetJSON("/checkout?country=IT").AssertForbidden()
	shop.Get(destination).AssertRedirect("/en/verify-email")
	queued := emails.Queued[mails.CustomerVerification]()
	if len(queued) != 1 || !queued[0].Mailable.English {
		t.Fatal("attesa una conferma email in inglese")
	}
	link := mustParseLink(t, queued[0].Mailable.URL)
	if !strings.HasPrefix(link.Path, "/en/verify-email/") {
		t.Fatalf("percorso di verifica: %q", link.Path)
	}
	shop.Get(link.RequestURI() + "&extra=changed").AssertForbidden()
	shop.Get(link.RequestURI()).AssertRedirect(destination)
	shop.Get(destination).AssertInertia("Shop/Cart/Checkout").AssertProp("quote.cart.lines.0.quantity", 2)
	shop.Get("/en/account/addresses/create?checkout=1").AssertProp("fromCheckout", true)
	shop.PostJSON("/en/account/addresses?checkout=1", map[string]any{
		"label": "Home", "is_default": true,
		"values": map[string]string{
			"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12",
			"shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM",
		},
	}).AssertRedirect("/en/checkout")
	shop.Get("/en/checkout").AssertProp("addresses.0.label", "Home").AssertProp("quote.cart.lines.0.quantity", 2)
	shop.Post("/en/logout", nil).AssertRedirect("/en/login").AssertGuest()
	shop.Get("/en/account/orders").AssertRedirect("/en/login")
	shop.Post("/en/login", credentials(email, password)).AssertRedirect("/en/account/orders").AssertAuthenticated()
	shop.Post("/en/logout", nil).AssertRedirect("/en/login")
	shop.Post("/en/forgot-password", url.Values{"email": {email}}).AssertRedirect("/en/forgot-password")
	resets := emails.Queued[mails.CustomerPasswordReset]()
	if len(resets) != 1 || !resets[0].Mailable.English {
		t.Fatal("atteso un recupero password in inglese")
	}
	reset := mustParseLink(t, resets[0].Mailable.URL)
	if !strings.HasPrefix(reset.Path, "/en/reset-password/") {
		t.Fatalf("percorso di recupero: %q", reset.Path)
	}
	shop.Get(reset.RequestURI()).AssertInertia("Shop/Auth/ResetPassword").AssertProp("email", email)
}

func TestMultilingualCheckoutMessagesAndShipment(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	admin.PutJSON(presentationPath+"/languages", map[string]any{"order": "it,en,fr,de,es", "primary": "it", "italian": true, "english": true, "revision": 0}).AssertRedirect(presentationPath)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	item := catalogProductData("merce-multilingua", "MERCE-MULTI")
	item["status"], item["price"], item["stock"], item["tax_class_id"] = "published", "12,20", 8, catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	id := catalogID(t, admin, "catalog_products", "slug", "merce-multilingua")
	shop.PostJSON("/cart/items", map[string]any{"product_id": id, "quantity": 2}).AssertRedirect("/cart?country=IT")
	for _, tc := range []struct{ code, required, subject string }{
		{"it", "Compila questo campo.", "Ordine R123 spedito"},
		{"en", "This field is required.", "Order R123 shipped"},
		{"fr", "Ce champ est obligatoire.", "Commande R123 expédiée"},
		{"de", "Dieses Feld ist erforderlich.", "Bestellung R123 wurde versandt"},
		{"es", "Este campo es obligatorio.", "Pedido R123 enviado"},
	} {
		prefix := "/" + tc.code
		if tc.code == "it" {
			prefix = ""
		}
		shop.Get(prefix+"/register").AssertProp("storeLocale", tc.code)
		shop.Get(prefix+"/cart").AssertProp("quote.lines.0.quantity", 2)
		shop.Get(prefix+"/checkout").AssertProp("storeLocale", tc.code)
		shop.PostJSON(prefix+"/checkout/guest-details", map[string]any{"kind": "private"}).AssertUnprocessable().AssertSee(tc.required)
		message := (mails.OrderNotice{Kind: mails.Shipment, Locale: tc.code, OrderReference: "R123"}).Build(shop.Context())
		if message.Subject != tc.subject {
			t.Errorf("%s: %q", tc.code, message.Subject)
		}
	}
}
