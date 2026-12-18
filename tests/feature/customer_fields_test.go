package feature_test

import (
	"fmt"
	"net/url"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/support/customerfields"
	"app/tests"
)

const customerFieldsSettings = "/admin/settings/customer-fields"

func TestAdminCustomerFieldSettingsApplyToRegistrationAndProfile(t *testing.T) {
	shop := tests.New(t)
	mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin.Get(customerFieldsSettings).AssertRedirect("/admin/login")
	regular := admin.Create(factories.User)
	admin.ActingAs(&regular).Get(customerFieldsSettings).AssertForbidden()
	user := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&user)
	admin.Get(customerFieldsSettings).AssertInertia("Admin/CustomerFields").AssertProp("choices.business.billing_company", "required")

	choices := customerfields.Policy{}.Choices(customerfields.All)
	private := choices[models.PrivateCustomer]
	business := choices[models.BusinessCustomer]
	private["email"] = customerfields.Hidden
	settings := map[string]any{"revision": 0, "choices": choices}
	admin.From(customerFieldsSettings).PutJSON(customerFieldsSettings, settings).AssertUnprocessable()
	private["email"] = customerfields.Required
	business["first_name"] = customerfields.Hidden
	business["last_name"] = customerfields.Optional
	business["account_phone"] = customerfields.Required
	admin.PutJSON(customerFieldsSettings, settings).AssertRedirect(customerFieldsSettings)
	admin.Get(customerFieldsSettings).AssertInertia("Admin/CustomerFields").AssertProp("revision", 1).
		AssertProp("choices.business.first_name", "hidden").AssertProp("choices.private.first_name", "required")
	admin.From(customerFieldsSettings).PutJSON(customerFieldsSettings, settings).AssertUnprocessable()

	shop.Get("/register").AssertInertia("Shop/Auth/Register").AssertProp("choices.business.first_name", "hidden")
	businessSignup := url.Values{
		"customer_type": {"business"}, "first_name": {"Valore nascosto"}, "email": {"business@example.test"},
		"password": {"A-business-password"}, "password_confirmation": {"A-business-password"},
	}
	shop.From("/register").Post("/register", businessSignup).AssertRedirectBackWithErrors("account_phone")
	businessSignup.Set("account_phone", "abc")
	shop.From("/register").Post("/register", businessSignup).AssertRedirectBackWithErrors("account_phone")
	businessSignup.Set("account_phone", "+39 021234567")
	shop.Post("/register", businessSignup).AssertRedirect("/verify-email")
	shop.AssertDatabaseHas("customers", db.Values{
		"email": "business@example.test", "customer_type": "business", "first_name": "", "last_name": "", "phone": "+39 021234567",
	})

	customer := createVerifiedCustomer(t, shop, "saved@example.test", models.BusinessCustomer)
	shop = shop.ActingAs(&customer)
	shop.Get("/account/profile").AssertInertia("Shop/Customer/Profile").AssertPropMissing("profile.first_name")
	shop.Put("/account/profile", url.Values{
		"customer_type": {"business"}, "revision": {"0"}, "account_phone": {"021234567"}, "first_name": {"Tentativo di modifica"},
	}).AssertRedirect("/account")
	shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "first_name": "Ada", "phone": "021234567"})
	shop.From("/account/profile").Put("/account/profile", url.Values{
		"customer_type": {"business"}, "revision": {"1"}, "account_phone": {"abc"},
	}).AssertRedirectBackWithErrors("account_phone")
	shop.From("/account/profile").Put("/account/profile", url.Values{
		"customer_type": {"business"}, "revision": {"0"}, "account_phone": {"123456789"},
	}).AssertRedirectBackWithErrors("revision")
	shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "revision": 1, "phone": "021234567"})
	private["first_name"] = customerfields.Optional
	business["account_phone"] = customerfields.Optional
	settings["revision"] = 1
	admin.PutJSON(customerFieldsSettings, settings).AssertRedirect(customerFieldsSettings)
	shop.Get("/account/profile").AssertInertia("Shop/Customer/Profile").AssertPropMissing("profile.first_name")
	shop.Put("/account/profile", url.Values{
		"customer_type": {"private"}, "revision": {"1"}, "last_name": {"Rossi"}, "account_phone": {""},
	}).AssertRedirect("/account")
	shop.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "customer_type": "private", "first_name": "Ada", "phone": nil})
}

func TestCustomerAddressAndBillingFieldsFollowPolicyAndStayPrivate(t *testing.T) {
	shop := tests.New(t)
	customer := createVerifiedCustomer(t, shop, "company@example.test", models.BusinessCustomer)
	other := createVerifiedCustomer(t, shop, "other@example.test", models.PrivateCustomer)
	shop.Get("/account/billing").AssertRedirect("/login")
	shop = shop.ActingAs(&customer)
	shop.Get("/account/addresses").AssertInertia("Shop/Customer/Addresses")
	shop.Get("/account/addresses/create").AssertInertia("Shop/Customer/AddressForm").AssertProp("values.shipping_country", "IT")

	shipping := map[string]string{
		"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "021234567", "shipping_country": "it",
		"shipping_street": "Via Roma", "shipping_number": "8", "shipping_city": "Milano", "shipping_region": "mi",
		"shipping_postal": "20100", "delivery_notes": "Suonare al citofono",
	}
	shop.PostJSON("/account/addresses", map[string]any{"label": "Ufficio", "values": map[string]string{"shipping_country": "IT"}}).
		AssertUnprocessable()
	shop.PostJSON("/account/addresses", map[string]any{"label": "Ufficio", "is_default": true, "values": shipping}).
		AssertRedirect("/account/addresses")
	shop.AssertDatabaseHas("customer_addresses", db.Values{
		"customer_id": customer.ID, "label": "Ufficio", "is_default": true, "shipping_country": "IT", "shipping_region": "MI",
	})
	id, err := db.Table("customer_addresses").WhereEq("customer_id", customer.ID).Value[int64](shop.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	addressURL := fmt.Sprintf("/account/addresses/%d", id)
	shop.Get(addressURL+"/edit").AssertInertia("Shop/Customer/AddressForm").AssertProp("values.delivery_notes", "Suonare al citofono")
	shop.NewBrowser().ActingAs(&other).Get(addressURL + "/edit").AssertNotFound()
	shop.NewBrowser().ActingAs(&other).PutJSON(addressURL, map[string]any{"revision": 0, "label": "Ufficio", "values": shipping}).AssertNotFound()

	shop.Get("/account/addresses").AssertProp("addresses.0.values.shipping_street", "Via Roma")
	shop.Get("/account").AssertProp("address.label", "Ufficio").AssertProp("address.values.shipping_city", "Milano").
		AssertProp("addressCount", 1).AssertProp("billing", nil)
	shop.NewBrowser().ActingAs(&other).Get("/account").AssertProp("address", nil).AssertProp("addressCount", 0)

	shop.PostJSON("/account/addresses", map[string]any{"label": "Magazzino", "is_default": true, "values": shipping}).
		AssertRedirect("/account/addresses")
	shop.AssertDatabaseHas("customer_addresses", db.Values{"id": id, "is_default": false, "revision": 1})
	shop.DeleteJSON(addressURL, map[string]any{"revision": 0}).AssertUnprocessable()
	shop.Post(addressURL, url.Values{"_method": {"DELETE"}, "revision": {"1"}}).AssertRedirect("/account/addresses")
	shop.AssertDatabaseMissing("customer_addresses", db.Values{"id": id})

	shop.Get("/account/billing").AssertInertia("Shop/Customer/Billing").AssertPropMissing("values.billing_first_name")
	billing := map[string]string{
		"billing_company": "Example Srl", "billing_first_name": "Ignorato", "billing_country": "IT", "billing_street": "Via Roma",
		"billing_number": "8", "billing_city": "Milano", "billing_region": "MI", "billing_postal": "20100",
		"vat_id": "IT12345678903", "recipient_code": "abcdefg", "pec": "contabilita@example.test",
	}
	form := url.Values{"_method": {"PUT"}, "revision": {""}}
	for field, value := range billing {
		form.Set("values["+field+"]", value)
	}
	shop.Post("/account/billing", form).AssertRedirect("/account")
	shop.AssertDatabaseHas("customer_billing", db.Values{
		"customer_id": customer.ID, "billing_company": "Example Srl", "billing_first_name": "", "invoice_requested": true,
		"vat_id": "12345678903", "recipient_code": "ABCDEFG", "pec": "contabilita@example.test",
	})
	shop.Get("/account").AssertProp("billing.billing_company", "Example Srl")
	shop.Get("/account/billing").AssertInertia("Shop/Customer/Billing").AssertProp("values.billing_company", "Example Srl")
	shop.NewBrowser().ActingAs(&other).Get("/account/billing").AssertInertia("Shop/Customer/Billing").
		AssertProp("billing.revision", nil).AssertPropMissing("values.billing_company")

	const billingPath = "/account/billing"
	form.Set("revision", "0")
	form.Set("values[billing_city]", "")
	form.Set("values[billing_street]", "Via da ripristinare")
	shop.From(billingPath).WithoutRedirects().Post(billingPath, form).AssertRedirectBackWithErrors("billing_city")
	billing["billing_street"] = "Via aggiornata"
	shop.NewBrowser().ActingAs(&customer).PutJSON(billingPath, map[string]any{"revision": 0, "values": billing}).
		AssertRedirect("/account")
	shop.Get(billingPath).AssertProp("billing.revision", 0).AssertProp("values.billing_street", "Via da ripristinare").
		AssertProp("values.billing_city", "")
	form.Set("values[billing_city]", "Milano")
	shop.From(billingPath).Post(billingPath, form).AssertRedirectBackWithErrors("revision")
	shop.AssertDatabaseHas("customer_billing", db.Values{"customer_id": customer.ID, "revision": 1, "billing_street": "Via aggiornata"})
}

func TestNativeProfileFieldRefreshDoesNotSaveAndPreservesTheRevision(t *testing.T) {
	shop := tests.New(t)
	customer := createVerifiedCustomer(t, shop, "profilo-html@example.test", models.PrivateCustomer)
	browser := shop.ActingAs(&customer)
	const page = "/en/account/profile"
	form := url.Values{
		"_method": {"PUT"}, "revision": {"0"}, "customer_type": {"business"}, "first_name": {""}, "last_name": {"Nuovo"},
	}
	browser.WithoutRedirects().Post(page+"/fields", form).AssertStatus(303).AssertRedirect(page)
	browser.Get(page).AssertProp("customerType", "business").AssertProp("revision", 0).
		AssertProp("profile.first_name", "").AssertProp("profile.last_name", "Nuovo")
	browser.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "customer_type": "private", "last_name": "Rossi", "revision": 0})

	shop.NewBrowser().ActingAs(&customer).PutJSON(page, map[string]any{
		"revision": 0, "customer_type": "private", "first_name": "Ada", "last_name": "Aggiornato",
	}).AssertRedirect("/en/account")
	form.Set("first_name", "Ada")
	browser.From(page).WithoutRedirects().Post(page, form).AssertRedirectBackWithErrors("revision")
	browser.Get(page).AssertProp("revision", 0).AssertProp("profile.last_name", "Nuovo")
	browser.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "customer_type": "private", "last_name": "Aggiornato", "revision": 1})
}

func createVerifiedCustomer(t *testing.T, client *laraveltest.Client, email string, kind models.CustomerType) models.Customer {
	t.Helper()
	now := date.Now(client.Context())
	customer := models.Customer{
		Email: email, FirstName: "Ada", LastName: "Rossi", CustomerType: kind,
		Password: "unused", EmailVerifiedAt: &now,
	}
	if err := model.Create(client.Context(), &customer); err != nil {
		t.Fatal(err)
	}
	return customer
}
