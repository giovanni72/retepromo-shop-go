package feature_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"app/database/factories"
	"app/models"
	"app/services"
	"app/tests"
	"go.laravel.com/db"
	"go.laravel.com/factory"
)

func TestAdminRemoReadOnlyScopeAndPermissions(t *testing.T) {
	c := tests.NewAdmin(t)
	owner := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&owner)
	const messages = "/admin/remo/messages"
	const settings = "/admin/remo/settings"
	admin.Get(messages).AssertStatus(404)
	services.From(admin.Context()).AISearch = true
	admin.NewBrowser().PostJSON(messages, map[string]any{}).AssertUnauthorized()
	const roles = "/admin/settings/roles"
	admin.PostJSON(roles, map[string]any{"name": "Lettore per Remo", "permissions": []string{"products.read"}}).AssertRedirect(roles)
	role := catalogID(t, admin, "admin_roles", "name", "Lettore per Remo")
	reader := admin.Create(factories.User.State(func(_ *factory.Faker, u *models.User) {
		u.IsAdmin, u.AdminActive, u.AdminRoleID = true, true, &role
	}))
	other := admin.NewBrowser().ActingAs(&reader)
	other.Get("/admin/remo/orders").AssertForbidden()
	for _, key := range []string{"penna", "penna-blu"} {
		item := catalogProductData(key, key)
		item["price"] = "1,20"
		item["stock"] = 500
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	id := catalogID(t, admin, "catalog_products", "slug", "penna")
	input := map[string]any{"question": "Penne senza categoria con almeno 500 pezzi", "plan": map[string]any{"tool": "search_products", "missing_category": true, "q": "penn", "stock": "500", "stock_op": "gte", "price": "1.20", "price_op": "lte"}}
	answer := admin.PostJSON(fmt.Sprintf("%s?selection=%d", messages, id), input).AssertOK().JSON[map[string]string]()
	if !strings.Contains(answer["answer"], "· 1") || answer["thread"] == "" || !strings.Contains(answer["filters"], "missing_category=true") {
		t.Fatal(answer)
	}
	admin.Get(answer["filters"]).AssertProp("products.total", 1)
	admin.NewBrowser().ActingAs(&owner).Get(messages).AssertJSONPath("messages.0.thread", answer["thread"])
	input["thread"] = answer["thread"]
	other.PostJSON(messages, input).AssertStatus(404)
	admin.PostJSON(messages, input).AssertOK()
	other.PutJSON(settings, map[string]any{"enabled": false}).AssertForbidden()
	admin.PutJSON(settings, map[string]any{"model": "invalid"}).AssertUnprocessable()
	for _, plan := range []map[string]any{{"tool": "delete_products"}, {"tool": "search_products", "stock": "1", "stock_op": "invalid"}, {"tool": "search_products", "brand": "unknown"}} {
		input["plan"] = plan
		admin.PostJSON(messages, input).AssertUnprocessable()
	}
	admin.Get(productsPath + "?selection=abc").AssertStatus(400)
	admin.Get(productsPath).AssertProp("products.total", 2)
	admin.PutJSON(settings, map[string]any{"enabled": false}).AssertOK()
	admin.Get("/admin/remo/orders").AssertForbidden()
	other.Get(messages).AssertStatus(404)
	admin.PostJSON("/admin/remo/interpret", map[string]any{"question": "ciao"}).AssertForbidden()
	admin.PostJSON(messages, input).AssertForbidden()
}

func TestAdminRemoAnalysisRespectsSelectionAndOrderQueues(t *testing.T) {
	admin := tests.NewAdmin(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	const messages = "/admin/remo/messages"
	for _, name := range []string{"zaino", "borsa"} {
		item := catalogProductData(name, name)
		item["manage_stock"] = name == "borsa"
		admin.WithoutRedirects().PostJSON(productsPath, item).AssertStatus(302)
	}
	id := catalogID(t, admin, "catalog_products", "slug", "zaino")
	input := map[string]any{"question": "Verifica selezione", "plan": map[string]any{"tool": "analyze_products"}}
	answer := admin.PostJSON(fmt.Sprintf("%s?selection=%d&status=draft", messages, id), input).AssertOK().JSON[map[string]string]()
	if !strings.HasPrefix(answer["answer"], "Schede verificate · 1\nSenza categoria · 1\nSenza immagine · 1\nEsauriti · 0") {
		t.Fatal(answer)
	}
	admin.Get(answer["filters"]).AssertProp("products.total", 1).AssertProp("products.data.0.id", id)
	answer = admin.PostJSON(messages, input).AssertOK().JSON[map[string]string]()
	if !strings.Contains(answer["answer"], "Esauriti · 1") {
		t.Fatal(answer)
	}
	admin.PostJSON(messages+"?selection=bad", input).AssertUnprocessable()
	for i, currency := range []string{"EUR", "USD"} {
		_, err := db.Table("shop_orders").InsertGetID(admin.Context(), db.Values{
			"created_at": time.Now(), "cart_id": i + 1, "cart_revision": 1, "gross_cents": 1200, "snapshot": db.NewJSON(map[string]string{"currency": currency}),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	admin.Get("/admin/remo/orders?work=shipment").AssertOK().AssertJSONPath("0.cents", "1200").AssertJSONPath("1.currency", "USD")
	admin.Get("/admin/remo/orders?work=unknown").AssertUnprocessable()
}
