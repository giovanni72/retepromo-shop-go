package feature_test

import (
	"app/internal/supplierconnectors/koala"
	"context"
	"net/url"
	"strconv"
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

type basicFixture struct {
	checkFixture
	requests int
}

func (b *basicFixture) SupplierFile(_ context.Context, r sc.FileRequest) ([]byte, error) {
	b.requests++
	return []byte(`{"barcodes":[{"barcode":"TEST","qta":12}]}`), nil
}

func TestSupplierBasicCooldown(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := new(basicFixture)
	services.From(ctx).Suppliers = api
	const path = "/admin/suppliers"
	card := map[string]any{"action": "save", "id": "basic", "name": "Basic", "active": true, "config": sc.Config{API: koala.Remotes["basic"].Endpoint}, "secrets": map[string]string{"catalog": "sensitive-basic"}}
	admin.PostJSON(path+"/connections", card).AssertRedirectContains("settings")
	stock := func() {
		admin.PostJSON(path, map[string]any{"action": "start", "supplier": "basic", "operation": "stock"}).AssertRedirectContains("run=")
	}
	stock()
	if api.requests != 1 {
		t.Fatal("primo accesso", api.requests)
	}
	admin.AssertDatabaseHas("supplier_values", db.Values{"supplier": "basic", "sku": "BAS-TEST", "stock": 12})
	if _, err := db.Exec(ctx, `update suppliers set checks=checks||'{"api":{"status":"ok"}}'::jsonb where id='basic'`); err != nil {
		t.Fatal(err)
	}
	card["revision"] = 1
	card["name"] = "Basic JHK"
	delete(card, "secrets")
	admin.PostJSON(path+"/connections", card).AssertRedirectContains("settings")
	admin.AssertDatabaseHas("suppliers", db.Values{"id": "basic", "revision": 2})
	stock()
	if api.requests != 1 {
		t.Fatalf("salvataggio scheda ha annullato il limite orario, richieste %d", api.requests)
	}
	if _, err := db.Exec(ctx, `update suppliers set checks=jsonb_set(checks,'{availability,at}',to_jsonb(now()-interval '61 minutes')) where id='basic' AND checks->'api' IS NULL`); err != nil {
		t.Fatal(err)
	}
	stock()
	if api.requests != 2 {
		t.Fatal("limite non scaduto o esito obsoleto", api.requests)
	}

}

func TestSupplierPresetCredentials(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := new(checkFixture)
	services.From(ctx).Suppliers = api
	const path = "/admin/suppliers/connections"
	for id, src := range koala.Remotes {
		channel := koala.Channel(id)
		config := sc.Config{API: src.Endpoint}
		if channel == "transfer" {
			endpoint, err := url.Parse(src.Endpoint)
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(endpoint.Port())
			if err != nil {
				t.Fatal(err)
			}
			config = sc.Config{Protocol: endpoint.Scheme, Host: endpoint.Hostname(), Port: port}
		}
		secrets := map[string]string{}
		for _, key := range src.Keys {
			secrets[key] = "sensitive-" + id + "-" + key
		}
		if id == "socim" {
			config.Portal = sc.SocimPortal
			secrets["portal_user"] = "sensitive-socim-portal_user"
			secrets["portal_password"] = "sensitive-socim-portal_password"
		}
		card := map[string]any{"action": "save", "id": id, "name": koala.Sources[id].Name, "active": true, "config": config, "secrets": secrets}
		admin.PostJSON(path, card).AssertRedirectContains("settings")
		card["revision"] = 1
		delete(card, "secrets")
		card["name"] = koala.Sources[id].Name + " Test"
		admin.PostJSON(path, card).AssertRedirectContains("settings")
		admin.AssertDatabaseHas("suppliers", db.Values{"id": id, "revision": 2})
		raw, e := db.SelectOne[string](ctx, "select row_to_json(s)::text from suppliers s where id=?", id)
		if e != nil || strings.Contains(raw, "sensitive-") {
			t.Fatal(id, "credenziali in chiaro")
		}
		if len(src.Keys) == 0 {
			continue
		}
		admin.PostJSON(path, map[string]any{"action": "check", "id": id, "channel": channel, "revision": 2}).AssertRedirectContains("settings")
		if api.probe.Supplier != id || api.probe.Endpoint != src.Endpoint || len(api.probe.Credentials) != len(src.Keys) {
			t.Fatal(id, "canale errato")
		}
		for _, key := range src.Keys {
			if api.probe.Credentials[key] != secrets[key] {
				t.Fatal(id, key)
			}
		}
	}
	admin.Get("/admin/suppliers?tab=settings").AssertOK().AssertDontSee("sensitive-")
}
