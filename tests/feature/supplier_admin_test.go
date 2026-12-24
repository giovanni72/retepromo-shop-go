package feature_test

import (
	"app/database/factories"
	"app/internal/supplierconnectors/camac"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"context"
	"fmt"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
	"net/url"
	"testing"
)

type camacFixture struct{}

func (camacFixture) Ready(context.Context) error { return nil }
func (camacFixture) Version() string             { return "1.0.0" }
func (camacFixture) Fetch(_ context.Context, r camac.Request) ([]byte, error) {
	if r.Token != "fixture-token" {
		return nil, fmt.Errorf("token errato")
	}
	switch r.Operation {
	case "brands", "options":
		return []byte(`[{"label":"Atlantis","value":"123"}]`), nil
	case "catalog":
		return []byte(`{"total_count":2,"items":[{"sku":"ABC-A-S","price":3.55,"custom_attributes":[{"attribute_code":"camac_color_name","value":"Blu"}]},{"sku":"ABC","name":"Polo","status":1}]}`), nil
	}
	return nil, fmt.Errorf("operazione non prevista")
}
func TestSupplierAdministration(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	svc := services.From(ctx)
	const path = "/admin/suppliers"
	admin.Get(path).AssertNotFound()
	svc.Suppliers = camacFixture{}
	admin.Get(path).AssertOK().AssertInertia("Admin/Suppliers/Index")
	admin.PostJSON(path, map[string]any{"action": "settings", "name": "Camac", "active": true, "token": "fixture-token"}).AssertRedirectContains(path)
	admin.Get(path+"?tab=settings").AssertOK().AssertProp("sources.0.catalog", true).AssertDontSee("fixture-token")
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "brands"}).AssertRedirectContains("run=")
	admin.Get(path+"?tab=brands").AssertOK().AssertProp("brands.0.name", "Atlantis")
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "catalog", "options": map[string]any{"brand": "123"}}).AssertRedirectContains("run=")
	admin.Get(path+"?tab=catalog&q=ABC-A").AssertOK().AssertProp("items.0.model", "CMC-ABC").AssertProp("counts.Variants", 1)
	id := catalogID(t, admin, "supplier_products", "model", "CMC-ABC")
	admin.Get(fmt.Sprintf("%s?tab=catalog&item=%d", path, id)).AssertOK().AssertProp("item.data.Variants.0.Net", 35500)
	admin.Upload(path, url.Values{"action": {"start"}, "operation": {"prices"}, "options[brand]": {"123"}, "options[fields][0]": {"prices"}, "options[ids][0]": {fmt.Sprint(id)}, "options[force]": {"0"}, "options[limit]": {"0"}}, webtest.File{Field: "file", Name: "netto.csv", Content: []byte("sku,prezzo unita\nABC-A-S,1.30\n")}).AssertRedirectContains("run=")
	admin.AssertDatabaseHas("supplier_values", db.Values{"sku": "CMC-ABC-A-S", "net": 13000})
	admin.Get(fmt.Sprintf("%s?tab=catalog&item=%d", path, id)).AssertOK().AssertProp("offers.CMC-ABC-A-S.net", 13000)
	admin.Get(fmt.Sprintf("%s/image?item=%d&position=999", path, id)).AssertNotFound()
	admin.PostJSON(path, map[string]any{"action": "profile", "name": "Prova", "frequency": 60, "operation": "brands"}).AssertRedirectContains("schedule")
	if _, err := suppliers.Profiles.WhereEq("name", "Prova").Update(ctx, db.Values{"next_at": db.Raw("now()-interval '1 minute'")}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := suppliers.Schedule(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := suppliers.Runs.WhereEq("operation", "brands").WhereEq("state", "queued").Count(ctx); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	svc.Managed = true
	admin.Get(path).AssertNotFound()
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "brands"}).AssertNotFound()
}
