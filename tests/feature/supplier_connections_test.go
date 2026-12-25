package feature_test

import (
	"context"
	"strings"
	"testing"

	"app/database/factories"
	sc "app/internal/supplierconnectors"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

type checkFixture struct {
	camacFixture
	probe sc.Probe
}

func (c *checkFixture) Check(_ context.Context, p sc.Probe) string { c.probe = p; return "ok" }

func TestSupplierConnections(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := new(checkFixture)
	svc := services.From(ctx)
	svc.Suppliers = api
	const path = "/admin/suppliers/connections"
	const page = "/admin/suppliers?tab=settings"
	config := map[string]any{"api": "https://catalog.example.org", "portal": sc.InnovaPortal, "protocol": "sftp", "host": "files.example.org", "port": 22, "sources": map[string][]string{"images": {"portal", "api"}, "stock": {"transfer", "file"}}}
	data := map[string]any{"id": "innova", "active": true, "action": "save", "name": "Innova", "config": config, "secrets": map[string]string{"catalog": "sensitive-catalog", "portal_user": "sensitive-user", "portal_password": "sensitive-password", "private_key": "sensitive-key"}}
	admin.PostJSON(path, data).AssertRedirectContains("settings")
	admin.Get(page).AssertOK().AssertProp("connections.0.revision", 1).AssertProp("connections.0.config.sources.images.1", "api").AssertDontSee("sensitive-")
	raw, e := db.SelectOne[string](ctx, "SELECT row_to_json(s)::text FROM suppliers s WHERE id='innova'")
	if e != nil || raw == "" || strings.Contains(raw, "sensitive-") {
		t.Fatal("cifratura", e)
	}
	data["revision"] = 1
	data["secrets"] = map[string]string{"portal_password": "sensitive-new"}
	data["remove"] = []string{"private_key"}
	admin.PostJSON(path, data).AssertRedirectContains("settings")
	admin.PostJSON(path, map[string]any{"action": "check", "id": "innova", "revision": 2, "channel": "portal"}).AssertRedirectContains("settings")
	if api.probe.Supplier != "innova" || api.probe.Endpoint != sc.InnovaPortal || len(api.probe.Credentials) != 2 || api.probe.Credentials["portal_password"] != "sensitive-new" || api.probe.Credentials["portal_user"] != "sensitive-user" {
		t.Fatal("isolamento portale")
	}
	admin.Get(page).AssertProp("connections.0.checks.portal.status", "ok").AssertDontSee("sensitive-")
	data["name"] = "stale"
	admin.PostJSON(path, data)
	data["revision"] = 2
	config["api"] = "https://other.example.org"
	admin.PostJSON(path, data)
	admin.AssertDatabaseHas("suppliers", db.Values{"name": "Innova", "revision": 2})
	vault, e := suppliers.Sources.WhereEq("id", "innova").Value[string](ctx, "vault")
	if e != nil || strings.Contains(vault, "private_key") {
		t.Fatal("rimozione", e)
	}
	admin.PostJSON(path, map[string]any{"id": "camac", "action": "save", "name": "Camac", "active": true, "secrets": map[string]string{"catalog": "fixture-token"}})
	admin.PostJSON("/admin/suppliers/settings", map[string]any{"action": "settings", "name": "stale", "token": "unexpected"})
	admin.PostJSON(path, map[string]any{"action": "check", "id": "camac", "revision": 1, "channel": "stock"})
	if api.probe.Supplier != "camac" || api.probe.Credentials["stock"] != "fixture-token" || len(api.probe.Credentials) != 1 {
		t.Fatal("fallback Camac")
	}
	admin.PostJSON(path, map[string]any{"id": "camac", "action": "save", "revision": 1, "name": "Camac", "remove": []string{"catalog"}})
	admin.Get(page).AssertProp("sources.0.catalog", false).AssertProp("connections.0.revision", 2)
	svc.Managed = true
	admin.PostJSON(path, data).AssertNotFound()
}
