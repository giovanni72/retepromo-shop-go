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
	"strings"
	"testing"
)

func TestSupplierAutomaticStockAndPartialPrices(t *testing.T) {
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
	for i := 1; i <= 9; i++ {
		m := fmt.Sprintf("CMC-ABC%d", i)
		p := camac.Product{Model: m, Name: m, Packs: 1}
		for _, sz := range []string{"S", "M"} {
			p.Variants = append(p.Variants, camac.Variant{SKU: m + "-B-" + sz, Color: "blue", Size: sz, Net: 20000})
		}
		check(suppliers.Items.Insert(ctx, db.Values{"supplier": "camac", "model": m, "name": m, "data": db.NewJSON(p), "brand": "123", "run_id": source}))
	}
	id := start("import", suppliers.Options{TaxID: catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT"), Fields: []string{"name", "prices", "variants"}}, nil)
	step(id, "review")
	confirm(id)
	_, err = db.Table("catalog_variants").WhereRaw("sku LIKE 'CMC-ABC%'").Update(ctx, db.Values{"stock": 40})
	check(err)
	var profile int64
	stock := func(n, skip int, state string) {
		var rows []string
		for i := 1; i <= 9; i++ {
			for j, sz := range []string{"S", "M"} {
				if i == 1 && j < skip {
					continue
				}
				sku := fmt.Sprintf("ABC%d-B-%s", i, sz)
				rows = append(rows, fmt.Sprintf(`%q:{"sku":%q,"available":%d}`, sku, sku, n))
			}
		}
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		f, e := z.Create("export_stockall.json")
		check(e)
		_, e = fmt.Fprintf(f, `{"tabular":{%s}}`, strings.Join(rows, ","))
		check(e)
		check(z.Close())
		id, e := suppliers.Start(ctx, u.ID, "stock", suppliers.Options{}, buf.Bytes(), true)
		check(e)
		if profile != 0 {
			_, e = suppliers.Runs.WhereEq("id", id).Update(ctx, db.Values{"profile_id": profile})
			check(e)
		}
		step(id, state)
		r, e := suppliers.Runs.Find[suppliers.Run](ctx, id)
		check(e)
		if skip > 0 && !strings.Contains(r.Message, "SKU assenti") {
			t.Fatal(r.Message)
		}
	}
	for _, n := range []int{30, 20, 10} {
		stock(n, 1, "completed")
		count, e := db.Table("catalog_variants").WhereRaw("sku LIKE 'CMC-ABC%' AND stock=?", n).Count(ctx)
		check(e)
		if count != 17 {
			t.Fatal(count)
		}
	}
	stock(12, 2, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 40})
	id = start("prices", suppliers.Options{}, []byte("sku,prezzo unita\nABC1-B-S,2.50\nABC2-B-S,2.50\n"))
	step(id, "review")
	_, e := db.Table("catalog_variants").WhereEq("sku", "CMC-ABC2-B-S").Update(ctx, db.Values{"stock": 5})
	check(e)
	check(db.Transaction(ctx, func(tx context.Context) error { return suppliers.Control(tx, id, "confirm") }))
	step(id, "partial")
	price := func() {
		v, e := db.Table("catalog_variants").WhereEq("sku", "CMC-ABC1-B-S").Value[int64](ctx, "price_cents")
		check(e)
		if v != 305 {
			t.Fatal(v)
		}
	}
	price()
	id, e = suppliers.Start(ctx, u.ID, "refresh", suppliers.Options{}, nil, true)
	check(e)
	step(id, "completed")
	price()
	for i, fields := range [][]string{{"old"}, nil} {
		check(suppliers.Profiles.Insert(ctx, db.Values{"name": fmt.Sprint(i), "actor": u.ID, "supplier": "camac", "operation": "stock", "frequency": 60, "automatic": true, "next_at": db.Raw(fmt.Sprintf("now()-interval '%d minutes'", 2-i)), "options": db.NewJSON(suppliers.Options{Fields: fields})}))
	}
	check(suppliers.Schedule(ctx))
	admin.AssertDatabaseHas("supplier_profiles", db.Values{"name": "0", "frequency": 0, "suspension": "campo non valido"})
	count, e := suppliers.Runs.WhereRaw("profile_id IS NOT NULL").Count(ctx)
	check(e)
	if count != 1 {
		t.Fatal(count)
	}

	profile, e = suppliers.Profiles.WhereEq("name", "1").Value[int64](ctx, "id")
	check(e)
	stock(12, 0, "completed")
	stock(13, 1, "completed")
	stock(14, 1, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 12})
	stock(11, 0, "completed")
	for range 2 {
		stock(11, 1, "completed")
	}
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 11})
	stock(11, 1, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 0})
	admin.AssertDatabaseHas("supplier_values", db.Values{"sku": "CMC-ABC1-B-S", "stock": 0})
	stock(12, 0, "completed")
	item, e := suppliers.Items.WhereEq("model", "CMC-ABC1").First[suppliers.Item](ctx)
	check(e)
	orig := item.Data.V
	excluded := orig
	excluded.Variants = nil
	_, e = suppliers.Items.WhereEq("id", item.ID).Update(ctx, db.Values{"data": db.NewJSON(excluded)})
	check(e)
	stock(3, 0, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 3})
	stock(15, 0, "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 3})
	stock(0, 0, "review")
	last, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
	check(e)
	confirm(last.ID)
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC1-B-S", "stock": 0})

	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Nuovo", "slug": "nuovo", "active": true}).AssertRedirectContains("/admin/catalog/references")
	target := catalogID(t, admin, "catalog_brands", "name", "Nuovo")
	check(suppliers.Brands.Insert(ctx, db.Values{"supplier": "camac", "code": "456", "brand_id": target, "name": "Nuovo"}))
	_, e = suppliers.Links.WhereEq("item_id", item.ID).Delete(ctx)
	check(e)
	_, e = suppliers.Items.WhereEq("id", item.ID).Update(ctx, db.Values{"missing": true})
	check(e)
	check(db.Transaction(ctx, func(tx context.Context) error { return suppliers.TransferBrand(tx, item.ID, "123", "456") }))
	admin.AssertDatabaseHas("supplier_products", db.Values{"id": item.ID, "brand": "456"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": item.Model, "brand_id": target})

}
