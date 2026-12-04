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
	"app/support/checkout"
	"app/tests"
)

func TestImmediateRegistrationReturnsToCheckoutAndCanPlaceOrder(t *testing.T) {
	shop := tests.New(t)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const page = "/admin/settings/customer-fields"
	const settings = page + "/registration"
	admin.Get(page).AssertProp("registration.mode", "session")
	admin.NewBrowser().PutJSON(settings, map[string]any{"revision": 0, "mode": "immediate"}).AssertUnauthorized()
	admin.PutJSON(settings, map[string]any{"revision": 0, "mode": "unknown"}).AssertUnprocessable()
	admin.PutJSON(settings, map[string]any{"revision": 0, "mode": "immediate", "guest_enabled": true}).AssertRedirect(page)
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": false})).AssertRedirect(methods)
	admin.Get(page).AssertProp("registration.guest_enabled", false).AssertProp("registration.revision", 2)
	admin.PutJSON(settings, map[string]any{"revision": 1, "mode": "session"}).AssertUnprocessable()

	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Corriere", "kind": "courier", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{"name": "Contrassegno", "kind": "cash_on_delivery", "active": true,
		"fee_kind": "fixed", "fee": "0", "threshold": "0"})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno")
	item := catalogProductData("ordine-attivazione", "ORDINE-ATTIVAZIONE")
	item["status"], item["price"], item["stock"] = "published", "12,20", 2
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "ordine-attivazione")
	buyer := shop.NewBrowser()
	buyer.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/cart?country=IT")
	buyer.Get("/checkout?country=IT").AssertRedirect("/login")
	buyer.Get("/register").AssertProp("registrationMode", "immediate")
	const email = "immediata@example.test"
	buyer.Post("/register", signup(email)).AssertRedirectContains("/checkout?country=IT").AssertAuthenticated()
	customer := catalogID(t, shop, "customers", "email", email)
	shop.AssertDatabaseHas("customers", db.Values{"id": customer, "active": true, "email_verified_at": nil, "email_verification_exempt": true})
	buyer.Get("/account").AssertInertia("Shop/Account")
	emails.AssertNothingSent()
	address, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": customer,
		"label": "Casa", "shipping_country": "IT", "shipping_street": "Via Roma", "shipping_postal": "00100", "shipping_city": "Roma"})
	if err != nil {
		t.Fatal(err)
	}
	saveCheckoutForAddress(t, buyer, address)
	review := buyer.Get(fmt.Sprintf("/checkout?address=%d&shipping=%d&payment=%d", address, shipping, payment)).
		AssertInertia("Shop/Cart/Checkout").Prop[string]("reviewToken")
	buyer.WithoutRedirects().PostJSON("/checkout/orders", map[string]any{"review_token": review, "confirm": true}).AssertStatus(302)
	shop.AssertDatabaseHas("shop_orders", db.Values{"customer_id": customer})
	edit := fmt.Sprintf("/admin/catalog/customers/%d", customer)
	admin.PutJSON(edit, map[string]any{"group_id": 1, "revision": 0, "values": map[string]string{"email": "nuovo@example.test"}}).AssertRedirect(edit)
	shop.AssertDatabaseHas("customers", db.Values{"id": customer, "email_verification_exempt": false})
	buyer.Get("/account").AssertRedirect("/login")
	buyer.Post("/login", credentials("nuovo@example.test", registrationPassword)).AssertRedirectContains("/account")
	buyer.Get("/account").AssertRedirect("/verify-email")
}

func TestRegistrationConfirmationRequiresAnExplicitOneUseActivation(t *testing.T) {
	env := laraveltest.Env(map[string]string{"MAIL_MAILER": "log", "APP_URL": "http://localhost:8000"})
	shop := tests.New(t, env)
	emails := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop, env)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const page = "/admin/settings/customer-fields"
	configuration := map[string]any{"revision": 0, "mode": "confirmation"}
	admin.PutJSON(page+"/registration", configuration).AssertUnprocessable().AssertJSONPath("errors.mode.0",
		"La conferma prima del login richiede un trasporto SMTP attivo e un indirizzo pubblico del negozio valido.")
	const transport = "/admin/settings/email/transport"
	smtp := map[string]any{"revision": 0, "enabled": true, "host": "127.0.0.1", "port": 2525, "security": "local",
		"sender_email": "negozio@example.test", "sender_name": "Negozio", "timeout_seconds": 5}
	admin.PutJSON(transport, smtp).AssertRedirect("/admin/settings/email?view=transport")
	admin.PutJSON(page+"/registration", configuration).AssertRedirect(page)

	const email = "attivazione@example.test"
	const notice = "/register/confirmation"
	buyer := shop.NewBrowser()
	buyer.Get("/register").AssertProp("registrationMode", "confirmation")
	buyer.Post("/register", signup(email)).AssertGuest().AssertRedirect(notice)
	id := catalogID(t, shop, "customers", "email", email)
	admin.Get(fmt.Sprintf("/admin/catalog/customers/%d", id)).AssertProp("pendingConfirmation", true)
	buyer.PostJSON("/login", map[string]string{"email": email, "password": registrationPassword}).AssertUnprocessable().AssertGuest()
	buyer.Post("/forgot-password", url.Values{"email": {email}}).AssertGuest()
	emails.AssertNothingSent()
	shop.AssertDatabaseHas("customers", db.Values{"id": id, "active": false, "email_verified_at": nil})
	shop.AssertDatabaseHas("customer_email_confirmations", db.Values{"customer_id": id, "email": email})
	shop.AssertDatabaseCount("shop_order_receipts", 1)

	send := func(index int) *url.URL {
		t.Helper()
		if err := checkout.SendReceipts(buyer.Context()); err != nil {
			t.Fatal(err)
		}
		delivered := emails.Sent[mails.CustomerActivation]()
		if len(delivered) != index || !delivered[index-1].Email.HasTo(email) {
			t.Fatal("il destinatario della conferma non corrisponde")
		}
		link, err := url.Parse(delivered[index-1].Mailable.URL)
		if err != nil || link.Host != "localhost:8000" || !strings.HasPrefix(link.Path, "/register/activation/") {
			t.Fatal("link di attivazione senza origine attendibile")
		}
		return link
	}
	first := send(1)
	token := func(link *url.URL) string { return strings.TrimPrefix(link.Path, "/register/activation/") }
	cipher, err := checkout.Receipts.WhereEq("confirmation_customer_id", id).
		SelectRaw("coalesce(payload->>'ConfirmationCiphertext', '') AS ciphertext").First[struct {
		Ciphertext string `json:"ciphertext"`
	}](buyer.Context())
	if err != nil || cipher.Ciphertext != "" {
		t.Fatal("un messaggio accettato mantiene il link di attivazione nella coda")
	}
	shop.AssertDatabaseMissing("customer_email_confirmations", db.Values{"digest": token(first)})
	scanner := shop.NewBrowser()
	scanner.Get(first.Path).AssertInertia("Shop/Auth/Activate").AssertProp("valid", true).
		AssertHeader("Referrer-Policy", "no-referrer").AssertHeader("Cache-Control", "no-store").AssertGuest()
	shop.AssertDatabaseHas("customers", db.Values{"id": id, "active": false})

	resend := func(address string) {
		t.Helper()
		buyer.Post(notice, url.Values{"email": {address}}).AssertGuest().AssertRedirect(notice)
	}
	resend(email)
	shop.AssertDatabaseCount("shop_order_receipts", 1)
	buyer.Travel(61 * time.Second)
	resend("sconosciuto@example.test")
	resend(email)
	second := send(2)
	scanner.Get(first.Path).AssertProp("valid", false).AssertPropMissing("token")
	scanner.PostJSON("/register/activation", map[string]string{"token": token(first)}).AssertUnprocessable()
	buyer.Travel(24*time.Hour + time.Second)
	buyer.Get(second.Path).AssertProp("valid", false)
	resend(email)
	third := send(3)

	buyer.Get(third.Path).AssertProp("valid", true).AssertGuest()
	buyer.Post("/register/activation", url.Values{"token": {token(third)}}).AssertRedirect("/login").AssertGuest()
	shop.AssertDatabaseMissing("customer_email_confirmations", db.Values{"customer_id": id})
	buyer.PostJSON("/register/activation", map[string]string{"token": token(third)}).AssertUnprocessable()
	buyer.Post("/login", credentials(email, registrationPassword)).AssertRedirect("/account").AssertAuthenticated()
	buyer.Get("/account").AssertOK()
	emails.AssertNotSent[mails.CustomerPasswordReset]()

	pending := shop.NewBrowser()
	const oldAddress = "da-correggere@example.test"
	const corrected = "corretta@example.test"
	pending.Post("/register", signup(oldAddress)).AssertRedirect(notice).AssertGuest()
	pendingID := catalogID(t, shop, "customers", "email", oldAddress)
	pendingEditor := fmt.Sprintf("/admin/catalog/customers/%d", pendingID)
	admin.PutJSON(pendingEditor, map[string]any{"group_id": 1, "revision": 0, "values": map[string]string{"email": corrected}}).
		AssertRedirect(pendingEditor)
	shop.AssertDatabaseHas("customer_email_confirmations", db.Values{"customer_id": pendingID, "email": corrected})
	eligible := checkout.Receipts.WhereEq("confirmation_customer_id", pendingID).WhereNull("discarded_at")
	if count, err := eligible.Count(shop.Context()); err != nil || count != 0 {
		t.Fatal("la modifica dell’email ha lasciato in coda un link destinato al vecchio indirizzo")
	}
	pending.Post(notice, url.Values{"email": {corrected}}).AssertGuest().AssertRedirect(notice)
	if count, err := eligible.Count(shop.Context()); err != nil || count != 1 {
		t.Fatal("l’indirizzo corretto deve poter richiedere un link")
	}
	admin.PutJSON(pendingEditor, map[string]any{"group_id": 1, "revision": 1, "active": true}).AssertRedirect("/admin/catalog/customers")
	shop.AssertDatabaseMissing("customer_email_confirmations", db.Values{"customer_id": pendingID})
	if count, err := eligible.Count(shop.Context()); err != nil || count != 0 {
		t.Fatal("l’attivazione amministrativa ha lasciato in coda un link")
	}

	smtp["revision"], smtp["enabled"] = 1, false
	admin.PutJSON(transport, smtp).AssertRedirect("/admin/settings/email?view=transport")
	other := shop.NewBrowser()
	const unavailable = "non-creato@example.test"
	other.From("/register").Post("/register", signup(unavailable)).AssertRedirectBackWithErrors("registration").AssertGuest()
	shop.AssertDatabaseMissing("customers", db.Values{"email": unavailable})
}

const registrationPassword = "Password-di-registrazione-2026"

func signup(email string) url.Values {
	return url.Values{"email": {email}, "customer_type": {"private"}, "first_name": {"Ada"}, "last_name": {"Rossi"},
		"password": {registrationPassword}, "password_confirmation": {registrationPassword}}
}
