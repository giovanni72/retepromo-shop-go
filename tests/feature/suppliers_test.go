package feature_test

import (
	"app/database/factories"
	"app/internal/shopmodules"
	"app/internal/supplierconnectors/camac"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"go.laravel.com/db"
	"testing"
)

func TestSupplierCamacLifecycle(t *testing.T) {
	c := tests.NewAdmin(t)
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	svc := services.From(ctx)
	svc.Suppliers = new(shopmodules.SupplierClient)
	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Atlantis", "slug": "atlantis", "active": true}).AssertRedirectContains("/admin/catalog/references")
	brand := catalogID(t, admin, "catalog_brands", "name", "Atlantis")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(suppliers.Sources.Insert(ctx, db.Values{"id": "camac", "name": "Camac"}))
	check(suppliers.Brands.Insert(ctx, db.Values{"supplier": "camac", "code": "123", "brand_id": brand, "name": "Atlantis"}))
	start := func(op string, o suppliers.Options, data []byte) int64 {
		id, err := suppliers.Start(ctx, u.ID, op, o, data, false)
		check(err)
		return id
	}
	step := func(id int64, state string) {
		t.Helper()
		for range 30 {
			more, e := suppliers.Step(ctx, id)
			check(e)
			if !more {
				break
			}
		}
		run, e := suppliers.Runs.Find[suppliers.Run](ctx, id)
		check(e)
		if run.State != state || state == "review" && run.Total == 0 {
			changes, _ := suppliers.Changes.WhereEq("run_id", id).Get[suppliers.Change](ctx)
			t.Fatalf("want %s, got %+v changes %+v", state, run, changes)
		}
	}
	confirm := func(id int64) {
		t.Helper()
		check(db.Transaction(ctx, func(tx context.Context) error { return suppliers.Control(tx, id, "confirm") }))
		step(id, "completed")
	}
	source := start("catalog", suppliers.Options{Brand: "123"}, nil)
	_, err := suppliers.Runs.WhereEq("id", source).Update(ctx, db.Values{"state": "completed"})
	check(err)
	p := camac.Product{Model: "CMC-ABC", Name: "Polo", Description: "Cotone", Packs: 5, Variants: []camac.Variant{{SKU: "CMC-ABC-B-S", Color: "blu", Size: "S", Net: 22000}}}
	check(suppliers.Items.Insert(ctx, db.Values{"supplier": "camac", "model": p.Model, "name": p.Name, "data": db.NewJSON(p), "brand": "123", "run_id": source}))
	id := start("import", suppliers.Options{TaxID: catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT"), Fields: []string{"name", "prices", "variants"}}, nil)
	step(id, "review")
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": p.Model})
	confirm(id)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": p.Model, "status": "draft", "packs": 5})
	sku := p.Variants[0].SKU
	old, e := db.Table("catalog_variants").WhereEq("sku", sku).Value[int64](ctx, "price_cents")
	check(e)
	id = start("prices", suppliers.Options{}, []byte("sku,prezzo unita\nABC-B-S,3.00\n"))
	step(id, "review")
	refresh, e := suppliers.Start(ctx, u.ID, "refresh", suppliers.Options{}, nil, true)
	check(e)
	step(refresh, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "price_cents": old})
	confirm(id)
	now, e := db.Table("catalog_variants").WhereEq("sku", sku).Value[int64](ctx, "price_cents")
	check(e)
	if old == now {
		t.Fatal("prezzo invariato")
	}
	cancelled := start("prices", suppliers.Options{}, []byte("sku,prezzo unita\nABC-B-S,3.50\n"))
	step(cancelled, "review")
	check(db.Transaction(ctx, func(tx context.Context) error { return suppliers.Control(tx, cancelled, "cancel") }))
	admin.AssertDatabaseHas("supplier_values", db.Values{"sku": sku, "net": 30000, "price_run": id})
	restore := start("restore", suppliers.Options{Restore: id}, nil)
	step(restore, "review")
	confirm(restore)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "price_cents": old})

	archive := func(n int) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		f, e := z.Create("export_stockall.json")
		check(e)
		_, e = fmt.Fprintf(f, `{"tabular":{"ABC-B-S":{"sku":"ABC-B-S","available":%d}}}`, n)
		check(e)
		check(z.Close())
		return buf.Bytes()
	}
	control := func(id int64, cmd string) {
		t.Helper()
		check(db.Transaction(ctx, func(tx context.Context) error { return suppliers.Control(tx, id, cmd) }))
	}
	id = start("stock", suppliers.Options{}, archive(18))
	control(id, "pause")
	step(id, "paused_queued")
	control(id, "resume")
	step(id, "review")
	confirm(id)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 18, "price_cents": old})
	variants := p.Variants
	p.Variants = []camac.Variant{}
	_, e = suppliers.Items.WhereEq("model", p.Model).Update(ctx, db.Values{"data": db.NewJSON(p)})
	check(e)
	zero, e := suppliers.Start(ctx, u.ID, "stock", suppliers.Options{}, archive(0), true)
	check(e)
	step(zero, "review")
	ch, e := suppliers.Changes.WhereEq("run_id", zero).First[suppliers.Change](ctx)
	check(e)
	if v, ok := ch.After.V.Variants[sku]; !ok || v.Stock != 0 {
		t.Fatal("zero esplicito ignorato", ch)
	}
	p.Variants = variants
	_, e = suppliers.Items.WhereEq("model", p.Model).Update(ctx, db.Values{"data": db.NewJSON(p)})
	check(e)
	other, e := suppliers.Start(ctx, u.ID, "import", suppliers.Options{Fields: []string{"stock"}}, nil, true)
	check(e)
	step(other, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 18})
	_, e = db.Table("catalog_variants").WhereEq("sku", sku).Update(ctx, db.Values{"stock": 17})
	check(e)
	control(zero, "confirm")
	step(zero, "partial")
	admin.AssertDatabaseHas("supplier_values", db.Values{"sku": sku, "stock": 18, "stock_run": id})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 17})
	step(start("stock", suppliers.Options{}, []byte("invalido")), "failed")
	step(start("prices", suppliers.Options{}, []byte("sku,prezzo unita\nIGNOTO,12\n")), "failed")
	_, e = suppliers.Links.WhereRaw("true").Delete(ctx)
	check(e)
	id = start("reconcile", suppliers.Options{}, nil)
	step(id, "review")
	confirm(id)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 17, "price_cents": old})
	_, e = db.Table("catalog_products").WhereEq("model", p.Model).Update(ctx, db.Values{"description": "Modifica manuale"})
	check(e)
	p.Description = "Nuovo testo"
	_, e = suppliers.Items.WhereEq("model", p.Model).Update(ctx, db.Values{"data": db.NewJSON(p)})
	check(e)
	step(start("descriptions", suppliers.Options{}, nil), "completed")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": p.Model, "description": "Modifica manuale"})
	id = start("descriptions", suppliers.Options{Force: true}, nil)
	step(id, "review")
	confirm(id)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": p.Model, "description": p.Description})
	p.Variants = nil
	_, e = suppliers.Items.WhereEq("model", p.Model).Update(ctx, db.Values{"data": db.NewJSON(p)})
	check(e)
	cleared := start("stock", suppliers.Options{}, archive(0))
	step(cleared, "review")
	confirm(cleared)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 0})
	p.Variants = variants
	_, e = suppliers.Items.WhereEq("model", p.Model).Update(ctx, db.Values{"data": db.NewJSON(p)})
	check(e)
	mixed := func(extra string) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		f, e := z.Create("export_stockall.json")
		check(e)
		_, e = fmt.Fprintf(f, `{"tabular":{"ABC-B-S":{"sku":"ABC-B-S","available":25},"BAD":{"sku":"BAD","available":null}%s}}`, extra)
		check(e)
		check(z.Close())
		return buf.Bytes()
	}
	step(start("stock", suppliers.Options{}, mixed("")), "failed")
	good, e := suppliers.Start(ctx, u.ID, "stock", suppliers.Options{}, mixed(`,"X":{"sku":"X","available":0},"Y":{"sku":"Y","available":1},"Z":{"sku":"Z","available":2}`), true)
	check(e)
	step(good, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 25})
	admin.AssertDatabaseMissing("supplier_values", db.Values{"sku": "CMC-BAD"})
	step(start("stock", suppliers.Options{}, archive(25)), "completed")
}
