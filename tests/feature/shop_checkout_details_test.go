package feature_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/models"
	"app/support/checkout"
	"app/support/customerfields"
	"app/tests"
)

func saveCheckoutForAddress(t *testing.T, browser *laraveltest.Client, addressID int64) {
	t.Helper()
	page := browser.Get("/checkout").AssertInertia("Shop/Cart/Checkout")
	details := page.Prop[checkout.Details]("details")
	details.Shipping = browser.Get(fmt.Sprintf("/checkout/addresses/%d", addressID)).AssertOK().JSON[map[string]string]()
	for field, value := range map[string]string{"phone": "+390612345678", "recipient_first_name": "Ada", "recipient_last_name": "Rossi",
		"shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"} {
		if details.Shipping[field] == "" {
			details.Shipping[field] = value
		}
	}
	browser.PostJSON("/checkout/details", struct {
		checkout.Details
		Revision int64 `json:"cart_revision"`
	}{details, page.Prop[int64]("cartRevision")}).AssertRedirect("/checkout")
}

func TestAddressBookAppliesSavedAddressWithoutOverwritingOrderDetails(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Corriere", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Contrassegno", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	item := catalogProductData("merce-rubrica", "MERCE-RUBRICA")
	item["status"], item["stock"], item["tax_class_id"] = "published", 6, catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	item["minimum_quantity"], item["packs"] = 1, 1
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-rubrica")
	customer := createVerifiedCustomer(t, shop, "checkout-address-book@example.test", models.PrivateCustomer)
	other := createVerifiedCustomer(t, shop, "checkout-private-address@example.test", models.PrivateCustomer)
	buyer := shop.ActingAs(&customer)
	const book = "/en/account/addresses"
	home := func(owner int64, street, phone, country string, defaultAddress bool) int64 {
		t.Helper()
		id, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": owner,
			"label": street, "is_default": defaultAddress, "phone": phone, "recipient_first_name": "Ada", "recipient_last_name": "Rossi",
			"shipping_country": country, "shipping_street": street, "shipping_number": "7", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	primary := home(customer.ID, "Via Roma", "+390612345678", "IT", true)
	secondary := home(customer.ID, "Via Appia", "+390612345679", "IT", false)
	abroad := home(customer.ID, "Rue Principale", "+33123456789", "FR", false)
	foreign := home(other.ID, "Via Riservata", "+390612345670", "IT", false)
	use := func(id int64) string { return fmt.Sprintf("%s/%d/use", book, id) }
	shop.NewBrowser().PostJSON(use(primary), nil).AssertUnauthorized()
	buyer.Get(book).AssertProp("cartRevision", nil)
	buyer.PostJSON(use(primary), map[string]int{"cart_revision": 0}).AssertUnprocessable().
		AssertJSONPath("errors.cart.0", "Your cart is empty.")
	shop.AssertDatabaseCount("shop_carts", 0)
	buyer.PutJSON("/account/billing", map[string]any{"invoice_requested": true, "values": map[string]string{
		"billing_country": "IT", "billing_street": "Via Fiscale", "billing_number": "9", "billing_city": "Roma",
		"billing_postal": "00100", "billing_region": "RM", "tax_id": "RSSMRA80A01H501U",
	}}).AssertRedirect("/account")
	buyer.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/cart?country=IT")
	revision := buyer.Get(book).Prop[int64]("cartRevision")
	payload := map[string]any{"cart_revision": revision}
	buyer.Get("/en/checkout").AssertProp("detailsAddress", primary).AssertProp("detailsSaved", false).
		AssertPropCount("addresses", 3).AssertDontSee("Via Riservata")
	buyer.Get(fmt.Sprintf("/en/checkout/addresses/%d", foreign)).AssertNotFound()
	buyer.Get(fmt.Sprintf("/en/checkout/addresses/%d", secondary)).AssertOK().AssertJSONPath("shipping_street", "Via Appia")
	buyer.PostJSON(use(foreign), payload).AssertNotFound()
	buyer.PostJSON(use(abroad), payload).AssertUnprocessable().
		AssertJSONPath("errors.address.0", "This address is in an unavailable shipping country.")
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)
	buyer.PostJSON(use(secondary), payload).AssertRedirect("/en/checkout")
	buyer.PostJSON(use(primary), payload).AssertUnprocessable().AssertJSONPath("errors.cart.0",
		"The cart or order details changed. Reload the page and try again.")
	page := buyer.Get("/en/checkout").AssertProp("detailsAddress", secondary).AssertProp("detailsSaved", true).
		AssertProp("details.contact.email", customer.Email).AssertProp("details.contact.account_phone", "+390612345679").
		AssertProp("details.shipping.shipping_street", "Via Appia").AssertProp("details.billing.billing_street", "Via Fiscale")
	details := page.Prop[checkout.Details]("details")
	details.Contact["email"] = "order-contact@example.test"
	details.Shipping["delivery_notes"] = "Suonare al secondo piano"
	details.Billing["billing_street"] = "Via Fiscale ordine"
	buyer.PostJSON("/en/checkout/details", struct {
		checkout.Details
		Revision int64 `json:"cart_revision"`
	}{details, page.Prop[int64]("cartRevision")}).AssertRedirect("/en/checkout")
	token := buyer.Get("/en/checkout").Prop[string]("reviewToken")
	if token == "" {
		t.Fatal("expected a quotation after saving the details")
	}
	payload["cart_revision"] = buyer.Get(book).Prop[int64]("cartRevision")
	buyer.PostJSON(use(primary), payload).AssertRedirect("/en/checkout")
	buyer.Get("/en/checkout").AssertProp("detailsAddress", primary).AssertProp("details.shipping.shipping_street", "Via Roma").
		AssertProp("details.shipping.delivery_notes", "Suonare al secondo piano").AssertProp("details.billing.billing_street", "Via Fiscale ordine").
		AssertProp("details.contact.email", "order-contact@example.test").AssertProp("details.contact.account_phone", "+390612345678")
	buyer.PostJSON("/en/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	shop.AssertDatabaseCount("shop_orders", 0)
	shop.AssertDatabaseHas("catalog_products", db.Values{"id": product, "stock": 6})
	shop.AssertDatabaseHas("customer_addresses", db.Values{"id": secondary, "is_default": false, "shipping_street": "Via Appia"})
	if _, err := db.Table("customer_addresses").WhereEq("id", primary).Update(shop.Context(), db.Values{"shipping_street": "Via Nuova"}); err != nil {
		t.Fatal(err)
	}
	buyer.Get("/en/checkout").AssertProp("detailsAddress", 0).AssertProp("details.shipping.shipping_street", "Via Roma")
}

func TestAccountCheckoutEditsOrderDetailsIndependentlyAndRechecksThem(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": false})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Corriere", "kind": "courier", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Contrassegno", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	shipping := catalogID(t, admin, "shop_checkout_methods", "name", "Corriere")
	payment := catalogID(t, admin, "shop_checkout_methods", "name", "Contrassegno")
	item := catalogProductData("merce-dati-ordine", "MERCE-DATI-ORDINE")
	item["status"], item["price"], item["stock"] = "published", "12,20", 6
	item["minimum_quantity"], item["packs"] = 1, 1
	item["tax_class_id"] = catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-dati-ordine")
	customer := createVerifiedCustomer(t, shop, "account-draft@example.test", models.PrivateCustomer)
	stranger := createVerifiedCustomer(t, shop, "stranger-draft@example.test", models.PrivateCustomer)
	address := func(owner int64, street string, primary bool) int64 {
		t.Helper()
		id, err := db.Table("customer_addresses").InsertGetID(shop.Context(), db.Values{"customer_id": owner, "label": street, "is_default": primary,
			"phone": "+390612345678", "recipient_first_name": "Ada", "recipient_last_name": "Rossi", "shipping_country": "IT",
			"shipping_street": street, "shipping_number": "7", "shipping_city": "Roma", "shipping_postal": "00100", "shipping_region": "RM"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	primary := address(customer.ID, "Via Roma", true)
	other := address(customer.ID, "Via Appia", false)
	foreign := address(stranger.ID, "Via Riservata", false)
	browser := shop.ActingAs(&customer)
	shop.NewBrowser().PostJSON("/checkout/details", map[string]any{}).AssertUnauthorized()
	browser.Get(fmt.Sprintf("/checkout/addresses/%d", foreign)).AssertNotFound()
	lookup := browser.Get(fmt.Sprintf("/checkout/addresses/%d", other)).AssertOK().AssertHeader("Cache-Control", "no-store")
	lookup.AssertJSONPath("shipping_street", "Via Appia")
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)
	browser.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/cart?country=IT")
	page := browser.Get("/en/checkout").AssertInertia("Shop/Cart/Checkout").AssertProp("details.contact.email", customer.Email).
		AssertProp("details.shipping.shipping_street", "Via Roma").AssertProp("addresses.0.is_default", true).
		AssertProp("detailsSaved", false).AssertProp("details.billing_same", true).AssertPropMissing("reviewToken")
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)
	browser.PutJSON("/account/billing", map[string]any{"invoice_requested": true, "values": map[string]string{
		"billing_country": "IT", "billing_street": "Via Fiscale", "billing_number": "9", "billing_city": "Roma",
		"billing_postal": "00100", "billing_region": "RM", "tax_id": "RSSMRA80A01H501U",
	}}).AssertRedirect("/account")
	browser.Get("/en/checkout").AssertPropMissing("details.billing_same").AssertProp("details.billing.billing_street", "Via Fiscale")
	legacyURL := fmt.Sprintf("/en/checkout?address=%d&shipping=%d&payment=%d", primary, shipping, payment)
	browser.Get(legacyURL).AssertPropMissing("reviewToken")
	contact := map[string]string{"email": "contact-for-order@example.test", "first_name": "Nome per ordine", "last_name": "Rossi"}
	shippingValues := page.Prop[checkout.Details]("details").Shipping
	shippingValues["shipping_street"] = "Via Appia"
	payload := map[string]any{"cart_revision": page.Prop[int64]("cartRevision"), "contact": contact, "kind": "business",
		"shipping": shippingValues, "invoice_requested": true, "billing_same": true,
		"billing": map[string]string{"tax_id": "RSSMRA80A01H501U", "billing_first_name": "Ada per la fattura"}}
	browser.PostJSON("/en/checkout/details", payload).AssertRedirect("/en/checkout")
	browser.PostJSON("/en/checkout/details", payload).AssertUnprocessable().AssertJSONPath("errors.cart.0", "The cart or order details changed. Reload the page and try again.")
	preview := fmt.Sprintf("/en/checkout?shipping=%d&payment=%d", shipping, payment)
	page = browser.Get(preview).AssertProp("details.kind", "private").AssertProp("details.shipping.shipping_street", "Via Appia").
		AssertProp("details.contact.email", "contact-for-order@example.test").AssertHeader("Cache-Control", "no-store")
	token := page.Prop[string]("reviewToken")
	if token == "" {
		t.Fatal("manca il preventivo della bozza account")
	}
	guest := shop.NewBrowser()
	guestCookie := guest.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).
		AssertRedirect("/cart?country=IT").AssertCookiePresent("retepromo_guest_cart").Cookie("retepromo_guest_cart")
	browser.WithCookie(guestCookie.Name, guestCookie.Value).PostJSON("/en/checkout/orders", map[string]any{"review_token": token, "confirm": true}).
		AssertUnprocessable().AssertJSONPath("errors.cart.0", "Finish merging the carts before continuing.")
	shop.AssertDatabaseCount("shop_orders", 0)
	if _, err := db.Table("customer_addresses").WhereEq("id", primary).Update(shop.Context(), db.Values{"shipping_street": "Via Modificata"}); err != nil {
		t.Fatal(err)
	}
	browser.Get(preview).AssertProp("details.shipping.shipping_street", "Via Appia")
	policy := customerfields.Policy{}.Choices(customerfields.All)
	policy[models.PrivateCustomer]["delivery_notes"] = customerfields.Required
	const fieldsPath = "/admin/settings/customer-fields"
	admin.PutJSON(fieldsPath, map[string]any{"revision": 0, "choices": policy}).AssertRedirect(fieldsPath)
	browser.PostJSON("/en/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable()
	page = browser.Get(preview).AssertPropMissing("reviewToken").
		AssertProp("detailsErrors", map[string]string{"shipping.delivery_notes": "This field is required."})
	shippingValues["delivery_notes"] = "Suonare al secondo piano"
	payload["cart_revision"] = page.Prop[int64]("cartRevision")
	browser.PostJSON("/en/checkout/details", payload).AssertRedirect("/en/checkout")
	token = browser.Get(preview).Prop[string]("reviewToken")
	if _, err := db.Table("catalog_products").WhereEq("id", product).Update(shop.Context(), db.Values{"price_cents": 1950}); err != nil {
		t.Fatal(err)
	}
	browser.PostJSON("/en/checkout/orders", map[string]any{"review_token": token, "confirm": true}).AssertUnprocessable().
		AssertJSONPath("errors.review.0", "Your quote has changed or expired. Update the total before confirming.")
	shop.AssertDatabaseCount("shop_orders", 0)
	accountCart := catalogID(t, shop, "shop_carts", "customer_id", customer.ID)
	line := catalogID(t, shop, "shop_cart_items", "cart_id", accountCart)
	token = browser.Get(preview).AssertProp("quote.cart.changed_price_ids", []int64{line}).
		AssertProp("quote.cart.totals.gross", "1950").Prop[string]("reviewToken")
	request := map[string]any{"review_token": token, "confirm": true}
	browser.WithoutRedirects().PostJSON("/en/checkout/orders", request).AssertStatus(302)
	orderID := catalogID(t, shop, "shop_orders", "customer_id", customer.ID)
	receipt := "/en/account/orders/" + orderReference(t, shop, orderID)
	browser.PostJSON("/en/checkout/orders", request).AssertRedirect(receipt)
	browser.Get(receipt).AssertProp("order.snapshot.address.shipping_street", "Via Appia").
		AssertProp("order.snapshot.billing.billing_street", "Via Appia").
		AssertProp("order.snapshot.billing.billing_first_name", "Ada per la fattura").
		AssertProp("order.snapshot.address.delivery_notes", "Suonare al secondo piano").
		AssertProp("order.snapshot.email", "contact-for-order@example.test").AssertProp("order.snapshot.locale", "en").
		AssertProp("order.snapshot.lines.0.unit_cents", 1950).AssertPropMissing("order.snapshot.lines.0.price_observation")
	shop.AssertDatabaseCount("shop_checkout_drafts", 0)
	shop.AssertDatabaseCount("shop_orders", 1)
	shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "email": customer.Email})
	shop.AssertDatabaseHas("customer_addresses", db.Values{"id": primary, "shipping_street": "Via Modificata"})
	shop.AssertDatabaseHas("customer_billing", db.Values{"customer_id": customer.ID, "billing_street": "Via Fiscale"})

	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{"countries": []string{"IT"}, "guest_enabled": true})).AssertRedirect(methods)
	for _, email := range []string{"first-guest-draft@example.test", "second-guest-draft@example.test"} {
		visitor := shop.NewBrowser()
		visitor.PostJSON("/cart/items", map[string]any{"product_id": product, "quantity": 1}).AssertRedirect("/cart?country=IT")
		visitor.PostJSON("/checkout/guest-details", checkout.Details{Kind: models.PrivateCustomer,
			Contact: map[string]string{"email": email, "first_name": "Ada", "last_name": "Rossi"}, Shipping: shippingValues}).AssertRedirect("/checkout")
		visitor.ActingAs(&customer).Get("/checkout").AssertProp("details.contact.email", "first-guest-draft@example.test").AssertProp("detailsSaved", true)
	}
	shop.AssertDatabaseCount("shop_checkout_drafts", 1)
}

func TestGuestCheckoutCopiesOnlyTheBillingAddressAndAllowsASeparateOne(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	const methods = "/admin/catalog/checkout-methods"
	admin.PutJSON(methods+"/settings", withFiscalRevision(t, admin, map[string]any{
		"countries": []string{"IT"}, "guest_enabled": true,
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Ritiro", "kind": "pickup", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0", "countries": []string{"IT"},
	})).AssertRedirect(methods)
	admin.PostJSON(methods, withMethodRevisions(t, admin, map[string]any{
		"name": "Contrassegno", "kind": "cash_on_delivery", "active": true, "fee_kind": "fixed", "fee": "0", "threshold": "0",
	})).AssertRedirect(methods)
	item := catalogProductData("merce-fatturazione", "MERCE-FATTURAZIONE")
	item["status"], item["stock"], item["tax_class_id"] = "published", 6, catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "merce-fatturazione")
	shop.PostJSON("/en/cart/items", map[string]any{"product_id": product, "quantity": 2}).AssertRedirect("/en/cart?country=IT")
	const page = "/en/checkout"
	const submit = page + "/guest-details"
	type submission struct {
		checkout.Details
		Revision int64 `json:"cart_revision"`
	}
	data := submission{Details: checkout.Details{
		Kind: models.PrivateCustomer, InvoiceRequested: true, BillingSame: true,
		Contact: map[string]string{"email": "billing@example.test", "first_name": "Ada", "last_name": "Rossi"},
		Shipping: map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "+390612345678",
			"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "12", "shipping_city": "Roma",
			"shipping_postal": "00100", "shipping_region": "RM", "delivery_notes": "Suonare al secondo piano"},
		Billing: map[string]string{"billing_first_name": "Intestataria", "tax_id": "RSSMRA80A01H501U",
			"billing_country": "FR", "billing_street": "Vecchia via", "billing_city": "Paris"},
	}, Revision: shop.Get(page).Prop[int64]("cartRevision")}
	business := data
	business.Kind, business.InvoiceRequested = models.BusinessCustomer, false
	business.Billing = map[string]string{"billing_company": "Impresa dimostrativa", "vat_id": "IT12345678903"}
	shop.PostJSON(submit, business).AssertRedirect(page)
	data.Revision = shop.Get(page).AssertProp("details.invoice_requested", true).AssertProp("details.billing.billing_country", "IT").
		AssertProp("details.billing.billing_company", "Impresa dimostrativa").AssertProp("details.billing.vat_id", "12345678903").
		Prop[int64]("cartRevision")
	shop.PostJSON(submit, data).AssertRedirect(page)
	shop.PostJSON(submit, data).AssertUnprocessable().AssertJSONPath("errors.cart.0",
		"The cart or order details changed. Reload the page and try again.")
	shop.Get(page).AssertProp("details.billing_same", true).
		AssertProp("details.billing.billing_street", "Via Roma").AssertProp("details.billing.billing_country", "IT").
		AssertProp("details.billing.billing_first_name", "Intestataria").AssertProp("details.billing.tax_id", "RSSMRA80A01H501U").
		AssertPropMissing("details.billing.delivery_notes")

	policy := customerfields.Policy{}.Choices(customerfields.All)
	policy[models.PrivateCustomer]["shipping_street"] = customerfields.Hidden
	policy[models.PrivateCustomer]["shipping_number"] = customerfields.Optional
	const fields = "/admin/settings/customer-fields"
	admin.PutJSON(fields, map[string]any{"revision": 0, "choices": policy}).AssertRedirect(fields)
	draft := shop.Get(page).AssertPropMissing("details.billing_same").
		AssertPropMissing("details.billing.billing_street").AssertProp("details.billing.billing_postal", "00100").
		AssertProp("detailsErrors.billing_same", "Complete the billing address separately.").
		AssertPropMissing("reviewToken")
	cartID, err := db.Table("shop_checkout_drafts").Value[int64](shop.Context(), "cart_id")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := checkout.LoadDraft(shop.Context(), cartID)
	if err != nil || saved == nil || !saved.Details.V.BillingSame || saved.Details.V.Billing["billing_street"] != "Via Roma" {
		t.Fatalf("il caricamento ha alterato la bozza persistente: %v, %v", saved, err)
	}
	data.Revision = draft.Prop[int64]("cartRevision")
	delete(data.Shipping, "shipping_number")
	shop.PostJSON(submit, data).AssertUnprocessable().
		AssertJSONPath("errors.billing_same.0", "Complete the billing address separately.")
	data.BillingSame = false
	data.Billing["billing_street"], data.Billing["billing_number"], data.Billing["billing_postal"] = "Rue Exemple", "7", "75001"
	shop.PostJSON(submit, data).AssertRedirect(page)
	token := shop.Get(page).AssertProp("details.billing.billing_street", "Rue Exemple").Prop[string]("reviewToken")
	receipt := shop.WithoutRedirects().PostJSON(page+"/guest-orders", map[string]any{"review_token": token, "confirm": true}).
		AssertStatus(302).Header.Get("Location")
	shop.Get(receipt).AssertProp("order.snapshot.billing.billing_street", "Rue Exemple").
		AssertProp("order.snapshot.billing.billing_first_name", "Intestataria").
		AssertProp("order.snapshot.billing.billing_country", "FR").AssertProp("order.snapshot.address.shipping_country", "IT").
		AssertProp("order.snapshot.address.delivery_notes", "Suonare al secondo piano")
}
