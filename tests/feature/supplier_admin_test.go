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
	"strings"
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
	admin.PostJSON(path+"/settings", map[string]any{"action": "settings", "name": "Camac", "active": true, "token": "fixture-token"}).AssertRedirectContains(path)
	admin.AssertDatabaseHas("operation_events", db.Values{"resource": "suppliers", "administrator_id": u.ID})
	admin.Get(path+"?tab=settings").AssertOK().AssertProp("sources.0.catalog", true).AssertDontSee("fixture-token")
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "brands"}).AssertRedirectContains("run=")
	admin.Get(path+"?tab=brands").AssertOK().AssertProp("brands.0.name", "Atlantis")
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "catalog", "options": map[string]any{"brand": "123"}}).AssertRedirectContains("run=")
	catalog := admin.Get(path+"?tab=catalog&q=ABC-A").AssertOK().AssertProp("items.0.model", "CMC-ABC").AssertProp("counts.Variants", 1)
	catalog.ReloadOnly("items", "total", "filters").AssertProp("items.0.model", "CMC-ABC").AssertProp("filters.q", "ABC-A").
		AssertPropMissing("references").AssertPropMissing("brands").AssertPropMissing("profiles").AssertPropMissing("counts")
	id := catalogID(t, admin, "supplier_products", "model", "CMC-ABC")
	admin.Get(fmt.Sprintf("%s?tab=catalog&item=%d", path, id)).AssertOK().AssertProp("item.data.Variants.0.Net", 35500)
	admin.Upload(path, url.Values{"action": {"start"}, "operation": {"prices"}, "options[brand]": {"123"}, "options[fields][0]": {"prices"}, "options[ids][0]": {fmt.Sprint(id)}, "options[force]": {"0"}, "options[limit]": {"0"}}, webtest.File{Field: "file", Name: "netto.csv", Content: []byte("sku,prezzo unita\n" + strings.Repeat("X,1.00\n", 160000) + "ABC-A-S,1.30\n")}).AssertRedirectContains("run=")
	admin.AssertDatabaseHas("supplier_snapshots", db.Values{"part": "chunk:1"})
	admin.AssertDatabaseHas("supplier_values", db.Values{"sku": "CMC-ABC-A-S", "net": 13000})
	admin.Get(fmt.Sprintf("%s?tab=catalog&item=%d", path, id)).AssertOK().AssertProp("offers.CMC-ABC-A-S.net", 13000)
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "catalog", "options": map[string]any{"brand": "123"}}).AssertRedirectContains("run=")
	admin.Get(fmt.Sprintf("%s?tab=catalog&item=%d", path, id)).AssertOK().AssertProp("offers.CMC-ABC-A-S.net", 35500).AssertProp("offers.CMC-ABC-A-S.source", "Catalogo")
	admin.Get(fmt.Sprintf("%s/image?item=%d&position=999", path, id)).AssertNotFound()
	admin.PostJSON(path+"/profiles", map[string]any{"action": "profile", "name": "Prova", "frequency": 60, "operation": "brands"}).AssertRedirectContains("schedule")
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
	admin.Get(path).AssertOK().AssertProp("profiles.0.name", "Prova")
	svc.Managed = true
	admin.Get(path).AssertNotFound()
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "brands"}).AssertNotFound()
}

func TestSupplierScheduleKeepsReviewUntilReplacementIsReady(t *testing.T) {
	c := tests.NewAdmin(t)
	u := c.Create(factories.User.State(factories.Admin))
	ctx := c.ActingAs(&u).Context()
	services.From(ctx).Suppliers = camacFixture{}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(suppliers.Sources.Insert(ctx, db.Values{"id": "camac", "name": "Camac"}))
	manual, e := suppliers.Start(ctx, u.ID, "stock", suppliers.Options{Brand: "123"}, nil, false)
	check(e)
	_, e = suppliers.Runs.WhereEq("id", manual).Update(ctx, db.Values{"state": "review"})
	check(e)
	id, e := suppliers.Profiles.InsertGetID(ctx, db.Values{"name": "Stock", "actor": u.ID, "supplier": "camac", "operation": "stock", "frequency": 60, "automatic": true, "options": db.NewJSON(suppliers.Options{Brand: "456"})})
	check(e)
	var last int64
	for attempt := 0; attempt < 3; attempt++ {
		_, e = suppliers.Profiles.WhereEq("id", id).Update(ctx, db.Values{"next_at": db.Raw("now()")})
		check(e)
		check(suppliers.Schedule(ctx))
		next, e := suppliers.Runs.WhereEq("profile_id", id).WhereEq("state", "queued").First[suppliers.Run](ctx)
		check(e)
		if last != 0 {
			c.AssertDatabaseHas("supplier_runs", db.Values{"id": last, "state": "review"})
		}
		c.AssertDatabaseHas("supplier_runs", db.Values{"id": manual, "state": "review"})
		if attempt == 0 {
			last = next.ID
			_, e = suppliers.Runs.WhereEq("id", last).Update(ctx, db.Values{"state": "review"})
			check(e)
		} else if attempt == 1 {
			_, e = suppliers.Runs.WhereEq("id", next.ID).Update(ctx, db.Values{"state": "failed"})
			check(e)
		} else {
			_, e = suppliers.Runs.WhereEq("id", next.ID).Update(ctx, db.Values{"state": "previewing"})
			check(e)
			_, e = suppliers.Step(ctx, next.ID)
			check(e)
			c.AssertDatabaseHas("supplier_runs", db.Values{"id": last, "state": "cancelled"})
			c.AssertDatabaseHas("supplier_runs", db.Values{"id": manual, "state": "review"})
		}
	}
}

type retryCatalog struct {
	camacFixture
	calls   int
	parents int
}

func (f *retryCatalog) Fetch(ctx context.Context, r camac.Request) ([]byte, error) {
	switch r.Operation {
	case "catalog":
		f.calls++
		if f.calls == 1 {
			return nil, fmt.Errorf("Camac HTTP 503")
		}
		return []byte(`{"total_count":4,"items":[{"sku":"OLD","name":"Altro marchio"},{"sku":"ABC-A-S","price":3},{"sku":"NEW","name":"Valido"},{"sku":"NEW-KIT","name":"Duplicato"}]}`), nil
	case "base":
		f.parents++
		return []byte(`{"sku":"ABC","name":"Scheda padre"}`), nil
	}
	return f.camacFixture.Fetch(ctx, r)
}

func TestSupplierRetryParentAndBrandConflict(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := new(retryCatalog)
	services.From(ctx).Suppliers = api
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	admin.PostJSON("/admin/suppliers/settings", map[string]any{"action": "settings", "name": "Camac", "active": true, "token": "fixture-token"}).AssertRedirectContains("/admin/suppliers")
	for _, code := range []string{"123", "456"} {
		check(suppliers.Brands.Insert(ctx, db.Values{"supplier": "camac", "code": code, "name": code}))
	}
	id, e := suppliers.Start(ctx, u.ID, "catalog", suppliers.Options{Brand: "456"}, nil, false)
	check(e)
	check(suppliers.Items.Insert(ctx, db.Values{"supplier": "camac", "brand": "123", "model": "CMC-OLD", "name": "Vecchio", "run_id": id, "data": db.NewJSON(camac.Product{Model: "CMC-OLD"})}))
	for range 2 {
		_, e = suppliers.Step(ctx, id)
		check(e)
	}
	if api.calls != 1 {
		t.Fatal("attesa non rispettata")
	}
	admin.AssertDatabaseHas("supplier_runs", db.Values{"id": id, "attempts": 1, "state": "queued"})
	_, e = suppliers.Runs.WhereEq("id", id).Update(ctx, db.Values{"retry_at": nil, "attempts": 3})
	check(e)
	api.calls = 0
	_, e = suppliers.Step(ctx, id)
	check(e)
	admin.AssertDatabaseHas("supplier_runs", db.Values{"id": id, "retryable": true, "state": "failed"})
	check(suppliers.Schedule(ctx))
	e = db.Transaction(ctx, func(tx context.Context) error { return suppliers.Control(tx, id, "retry") })
	check(e)
	for range 8 {
		more, e := suppliers.Step(ctx, id)
		check(e)
		if !more {
			break
		}
	}
	if api.calls != 2 || api.parents != 1 {
		t.Fatal(api)
	}
	admin.AssertDatabaseHas("supplier_runs", db.Values{"id": id, "state": "partial"})
	admin.AssertDatabaseHas("supplier_products", db.Values{"model": "CMC-ABC", "brand": "456"})
	admin.AssertDatabaseHas("supplier_products", db.Values{"model": "CMC-NEW", "name": "VALIDO NEW"})
	admin.AssertDatabaseHas("supplier_products", db.Values{"model": "CMC-OLD", "brand": "123"})
	check(suppliers.Schedule(ctx))
	admin.AssertDatabaseMissing("supplier_snapshots", db.Values{"run_id": id})
}
