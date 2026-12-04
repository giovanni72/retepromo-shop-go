package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/mailtest"

	"app/database/factories"
	"app/mails"
	"app/models"
	"app/tests"
)

func TestAdministratorManagesCustomerRecordsWithoutRewritingOrders(t *testing.T) {
	shop := tests.New(t)
	admin := tests.AdminOnSharedDatabase(t, shop)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	const dir = "/admin/catalog/customers"
	const pass = "Iniziale-password-2026"
	profile := map[string]string{"email": "Ada@Example.Test", "first_name": "Ada", "last_name": "Rossi", "account_phone": "021234567"}
	input := map[string]any{"customer_type": "private", "group_id": 1, "active": true, "password": pass, "password_confirmation": pass, "values": profile}
	admin.NewBrowser().Get(dir + "/new").AssertRedirect("/admin/login")
	admin.Get(dir+"/new").AssertInertia("Admin/Customers/Editor").AssertProp("customer.id", 0)
	admin.WithoutRedirects().PostJSON(dir, input).AssertStatus(302)
	id := catalogID(t, admin, "customers", "email", "ada@example.test")
	path := fmt.Sprintf("%s/%d", dir, id)
	profile["account_phone"] = ""
	admin.PostJSON(dir, input).AssertUnprocessable().AssertJSONPath("errors.email.0", "Esiste già un account con questo indirizzo email.")
	admin.AssertDatabaseHas("customers", db.Values{"id": id, "email_verified_at": nil, "phone": "021234567"})
	admin.Get(path).AssertProp("active", true).AssertProp("values.email", "ada@example.test").AssertPropMissing("customer.password")
	if _, err := db.Table("customers").WhereEq("id", id).Update(shop.Context(), db.Values{"email_verified_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	account := shop.NewBrowser()
	account.Post("/login", credentials("ada@example.test", pass)).AssertRedirect("/account")

	address := map[string]string{"recipient_first_name": "Ada", "recipient_last_name": "Rossi", "phone": "021234567",
		"shipping_country": "IT", "shipping_street": "Via Roma", "shipping_number": "10",
		"shipping_postal": "20100", "shipping_city": "Milano", "shipping_region": "MI",
		"shipping_company": "Società di prova", "shipping_extra": "", "delivery_notes": ""}
	admin.PostJSON(path+"/addresses", map[string]any{"label": "Casa", "is_default": true, "values": address}).AssertRedirect(path + "?tab=addresses")
	first := catalogID(t, admin, "customer_addresses", "label", "Casa")
	admin.PostJSON(path+"/addresses", map[string]any{"label": "Ufficio", "is_default": true, "values": address}).AssertRedirect(path + "?tab=addresses")
	second := catalogID(t, admin, "customer_addresses", "label", "Ufficio")
	account.Get("/account/addresses").AssertProp("addresses.0.id", second).AssertProp("addresses.0.isDefault", true)
	firstURL := fmt.Sprintf("%s/addresses/%d", path, first)
	admin.PutJSON(firstURL, map[string]any{"label": "Casa vecchia", "revision": 0, "values": address}).AssertUnprocessable()
	admin.AssertDatabaseHas("customer_addresses", db.Values{"id": first, "revision": 1, "is_default": false})
	address["shipping_company"] = ""
	admin.PutJSON(firstURL, map[string]any{"label": "Casa", "revision": 1, "values": address}).AssertRedirect(path + "?tab=addresses")
	admin.AssertDatabaseHas("customer_addresses", db.Values{"id": first, "revision": 2, "shipping_company": ""})
	other := createVerifiedCustomer(t, shop, "altro@example.test", models.PrivateCustomer)
	admin.Get(fmt.Sprintf("%s/%d/addresses/%d", dir, other.ID, first)).AssertNotFound()
	admin.DeleteJSON(fmt.Sprintf("%s/addresses/%d", path, second), map[string]any{"revision": 0}).AssertRedirect(path + "?tab=addresses")
	admin.AssertDatabaseMissing("customer_addresses", db.Values{"customer_id": id, "is_default": true})

	billing := map[string]string{"billing_country": "IT", "billing_street": "Via Milano", "billing_number": "2",
		"billing_postal": "20100", "billing_city": "Milano", "billing_region": "MI", "tax_id": "RSSMRA80A01H501U",
		"billing_company": "", "billing_extra": ""}
	admin.PutJSON(path+"/billing", map[string]any{"values": billing, "invoice_requested": true}).AssertRedirect(path + "?tab=billing")
	account.Get("/account/billing").AssertProp("values.billing_street", "Via Milano").AssertProp("billing.invoiceRequested", true)
	admin.DeleteJSON(path+"/billing", map[string]any{"revision": 0}).AssertRedirect(path + "?tab=billing")
	admin.PutJSON(path+"/billing", map[string]any{"values": billing}).AssertRedirect(path + "?tab=billing")
	account.PutJSON("/account/billing", map[string]any{"revision": 0, "values": billing}).AssertUnprocessable()
	admin.AssertDatabaseHas("customer_billing", db.Values{"customer_id": id, "revision": 1})

	order, err := db.Table("shop_orders").InsertGetID(shop.Context(), db.Values{
		"customer_id": id, "cart_id": 101, "cart_revision": 1, "gross_cents": 1000, "created_at": time.Now(),
		"snapshot": db.NewJSON(map[string]string{"name": "Ada Rossi", "email": "ada@example.test", "currency": "EUR"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	appendOrder := func(customerID *int64, gross int) int64 {
		t.Helper()
		id, err := db.Table("shop_orders").InsertGetID(shop.Context(), db.Values{
			"customer_id": customerID, "gross_cents": gross, "created_at": time.Now(),
			"snapshot": db.NewJSON(map[string]string{"currency": "EUR"}),
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	var latest int64
	for i := range 20 {
		latest = appendOrder(&id, 1001+i)
	}
	appendOrder(&other.ID, 3000)
	appendOrder(nil, 3500)
	firstPage := admin.Get(path).AssertProp("orders.total", 21).AssertProp("orders.last_page", 2).
		AssertProp("orders.data.0.id", latest).AssertPropMissing("orders.data.0.snapshot").AssertPropMissing("orders.data.20")
	next, err := url.Parse(firstPage.Prop[string]("orders.next_page_url"))
	if err != nil || next.Path != path || next.Query().Get("orders_page") != "2" || next.Query().Get("tab") != "orders" {
		t.Fatalf("link alla seconda pagina ordini: %v, errore: %v", next, err)
	}
	admin.Get(next.RequestURI()).AssertProp("initialTab", "orders").AssertProp("orders.current_page", 2).
		AssertProp("orders.data.0.id", order).AssertPropMissing("orders.data.1")
	admin.Get(path+"?orders_page=99999").AssertProp("initialTab", "orders").AssertProp("orders.current_page", 2).
		AssertProp("orders.data.0.id", order)
	admin.Get(path+"?orders_page=invalid").AssertProp("orders.current_page", 1).AssertProp("orders.data.0.id", latest)
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura clienti", "permissions": []string{"customers.read"}}).AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura clienti")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &roleID
	}))
	viewer := admin.NewBrowser().ActingAs(&employee)
	viewer.Get(next.RequestURI()).AssertPropMissing("orders").AssertPropMissing("initialTab")
	viewer.Get(firstURL).AssertOK()
	viewer.PutJSON(firstURL, map[string]any{"label": "Impedito"}).AssertForbidden()
	viewer.PostJSON(path+"/access", map[string]any{"revision": 0, "confirm": true}).AssertForbidden()

	profile["email"] = "ada-nuova@example.test"
	admin.PutJSON(path, map[string]any{"group_id": 1, "customer_type": "private", "revision": 0, "active": true, "values": profile}).AssertRedirect(path)
	admin.AssertDatabaseHas("customers", db.Values{"id": id, "email": "ada-nuova@example.test", "email_verified_at": nil, "access_version": 1, "phone": nil})
	account.Get("/account").AssertRedirect("/login")
	snapshot, err := db.Table("shop_orders").WhereEq("id", order).SelectRaw("snapshot->>'email' AS email").First[struct {
		Email string `json:"email"`
	}](shop.Context())
	if err != nil || snapshot.Email != "ada@example.test" {
		t.Fatalf("email storica dell’ordine: %q, errore: %v", snapshot.Email, err)
	}
}

func TestAssistedCustomerRecoveryRevokesOlderLinksAndIsSingleUse(t *testing.T) {
	shop := tests.New(t)
	mailbox := mailtest.New(shop)
	admin := tests.AdminOnSharedDatabase(t, shop)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	customer := createVerifiedCustomer(t, shop, "recupero@example.test", models.PrivateCustomer)
	path := fmt.Sprintf("/admin/catalog/customers/%d/access", customer.ID)
	guest := shop.NewBrowser()
	guest.Post("/forgot-password", url.Values{"email": {customer.Email}}).AssertRedirect("/forgot-password")
	oldURL := mailbox.Queued[mails.CustomerPasswordReset]()[0].Mailable.URL
	old, err := url.Parse(oldURL)
	if err != nil {
		t.Fatal(err)
	}
	guest.Get(old.RequestURI()).AssertProp("email", customer.Email)
	issue := map[string]any{"revision": 0, "confirm": true, "recovery": true}
	result := admin.PostJSON(path, issue).AssertOK().AssertHeader("Cache-Control", "no-store").AssertJSONPath("revision", 1)
	link, err := url.Parse(result.JSON[struct {
		Link string `json:"link"`
	}]().Link)
	if err != nil || !strings.HasPrefix(link.Path, "/reset-password/assist-") {
		t.Fatal("link di recupero non valido")
	}
	token := strings.TrimPrefix(link.Path, "/reset-password/")
	admin.AssertDatabaseMissing("customer_assisted_resets", db.Values{"digest": token})
	admin.PostJSON(path, issue).AssertUnprocessable()
	guest.Get(old.RequestURI()).AssertPropMissing("token")
	guest.Get(link.RequestURI()).AssertProp("email", customer.Email)
	password := "Nuova-password-recupero-123"
	values := map[string]any{"token": token, "email": customer.Email, "password": password, "password_confirmation": password}
	guest.PostJSON("/reset-password", values).AssertRedirect("/login")
	guest.PostJSON("/reset-password", values).AssertUnprocessable()
	guest.Get(link.RequestURI()).AssertPropMissing("token")
	guest.Post("/login", credentials(customer.Email, password)).AssertRedirect("/account")
	admin.AssertDatabaseHas("customers", db.Values{"id": customer.ID, "access_version": 2, "revision": 2})

	issue["revision"] = 2
	next := admin.PostJSON(path, issue).AssertOK().JSON[struct {
		Link string `json:"link"`
	}]()
	expiring, err := url.Parse(next.Link)
	if err != nil {
		t.Fatal(err)
	}
	guest.Get("/account").AssertRedirect("/login")
	shop.NewBrowser().Travel(31 * time.Minute).Get(expiring.RequestURI()).AssertPropMissing("token")
}
