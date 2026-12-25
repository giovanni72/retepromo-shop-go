package feature_test

import (
	"app/database/factories"
	"app/internal/supplierconnectors/camac"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"bytes"
	"context"
	"fmt"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"image"
	"image/png"
	"testing"
)

type directFixture struct {
	camacFixture
	price      int
	desc       string
	absent     bool
	status     int
	incomplete bool
}

func (f *directFixture) Fetch(ctx context.Context, r camac.Request) ([]byte, error) {
	switch r.Operation {
	case "catalog":
		if f.incomplete {
			return []byte(`{"total_count":10,"items":[]}`), nil
		}
		if f.absent {
			return []byte(`{"total_count":2,"items":[{"sku":"OTHER","name":"Other"},{"sku":"OTHER-N-S","price":3}]}`), nil
		}
		return []byte(fmt.Sprintf(`{"total_count":4,"items":[{"sku":"ABC-A-S","price":%d},{"sku":"ABC","name":"Polo","custom_attributes":[{"attribute_code":"short_description","value":"%s"}],"media_gallery_entries":[{"file":"/a/photo.png"}]},{"sku":"BAD","name":"Scarto"},{"sku":"BAD-B-S","price":0}]}`, f.price, f.desc)), nil
	case "image":
		var b bytes.Buffer
		err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 200+f.price, 200)))
		return b.Bytes(), err
	case "base":
		if f.status > 0 {
			return nil, fmt.Errorf("Camac HTTP %d", f.status)
		}
		return []byte(`{"sku":"ABC"}`), nil
	}
	return f.camacFixture.Fetch(ctx, r)
}

func TestSupplierDirectBrand(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := &directFixture{price: 10, desc: "Prima"}
	services.From(ctx).Suppliers = api
	const path = "/admin/suppliers"
	admin.PostJSON(path+"/settings", map[string]any{"action": "settings", "name": "Camac", "active": true, "token": "fixture-token"}).AssertRedirectContains(path)
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "brands"}).AssertRedirectContains("run=")
	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Atlantis", "slug": "atlantis", "active": true}).AssertRedirectContains("/admin/catalog/references")
	brand := catalogID(t, admin, "catalog_brands", "name", "Atlantis")
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	if _, err := db.Exec(admin.Context(), `INSERT INTO catalog_categories(id,name,slug) VALUES(701,'Felpe','felpe'),(702,'Sport','sport')`); err != nil {
		t.Fatal(err)
	}
	run := func(op, state string) {
		t.Helper()
		admin.PostJSON(path+"/brands", map[string]any{"action": "direct", "brand": "123", "operation": op, "category_ids": []int64{701, 702}, "local": brand, "fields": []string{}, "options": map[string]any{"tax_id": tax}}).AssertRedirectContains("run=")
		r, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
		if e != nil || r.State != state || r.Operation != op {
			rows, _ := suppliers.Changes.WhereEq("run_id", r.ID).Select("message").Get[string](ctx)
			t.Fatalf("operazione %s %+v %v %v", op, r, e, rows)
		}
	}
	run("import", "partial")
	admin.AssertDatabaseMissing("catalog_products", db.Values{"model": "CMC-BAD"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "status": "draft", "description": "Prima"})
	id := catalogID(t, admin, "catalog_products", "model", "CMC-ABC")
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": id, "category_id": 701})
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": id, "category_id": 702})
	photo := func() int64 {
		v, e := db.Table("catalog_products").WhereEq("model", "CMC-ABC").Value[int64](ctx, "media_id")
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	first := photo()
	if _, e := suppliers.Links.WhereRaw("true").Delete(ctx); e != nil {
		t.Fatal(e)
	}
	api.price = 11
	api.desc = "Seconda"
	run("refresh", "completed")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "description": "Prima", "media_id": first})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC-A-S", "price_cents": 1342})
	admin.PostJSON(path, map[string]any{"action": "start", "operation": "descriptions"}).AssertRedirectContains("run=")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "description": "Prima"})
	api.price = 12
	run("descriptions", "completed")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "description": "Seconda", "media_id": first})
	run("images", "completed")
	if first == photo() {
		t.Fatal("foto non aggiornata")
	}
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "CMC-ABC-A-S", "price_cents": 1342})
	if _, e := db.Table("catalog_products").WhereEq("model", "CMC-ABC").Update(ctx, db.Values{"status": "published"}); e != nil {
		t.Fatal(e)
	}
	run("outlet", "completed")
	api.absent = true
	api.incomplete = true
	run("outlet", "failed")
	api.incomplete = false
	run("outlet", "partial")
	api.status = 503
	run("outlet", "previewing")
	retry, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
	if e != nil || retry.RetryAt == nil || retry.Attempts != 1 {
		t.Fatal(retry, e)
	}
	admin.PostJSON(path+"/controls", map[string]any{"action": "cancel", "id": retry.ID}).AssertRedirectContains("run=")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "status": "published"})
	api.status = 404
	run("outlet", "review")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "status": "published"})
	last, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
	if e != nil {
		t.Fatal(e)
	}
	if !last.MassOutlet {
		t.Fatal("manca soglia outlet")
	}
	if suppliers.Control(ctx, last.ID, "confirm") == nil {
		t.Fatal("conferma ordinaria accettata")
	}
	admin.PostJSON(path+"/controls", map[string]any{"action": "confirm_mass", "id": last.ID}).AssertRedirectContains("run=")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "status": "draft"})

	admin.PostJSON(path, map[string]any{"action": "start", "operation": "restore", "options": map[string]any{"restore": last.ID}}).AssertRedirectContains("run=")
	restore, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
	if e != nil || restore.State != "review" {
		t.Fatal(restore, e)
	}
	admin.PostJSON(path+"/controls", map[string]any{"action": "confirm", "id": restore.ID}).AssertRedirectContains("run=")
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "status": "published"})

	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Nuovo", "slug": "nuovo", "active": true}).AssertRedirectContains("/admin/catalog/references")
	target := catalogID(t, admin, "catalog_brands", "name", "Nuovo")
	if err := suppliers.Brands.Insert(ctx, db.Values{"supplier": "camac", "code": "456", "name": "Nuovo", "brand_id": target}); err != nil {
		t.Fatal(err)
	}
	item := catalogID(t, admin, "supplier_products", "model", "CMC-ABC")
	admin.Get(fmt.Sprintf("%s?tab=catalog&item=%d", path, item)).AssertOK().AssertProp("item.Missing", true)
	move := map[string]any{"action": "transfer", "from": "123", "brand": "456", "id": item}
	admin.PostJSON(path+"/transfers", move).AssertRedirectContains("tab=catalog")
	admin.AssertDatabaseHas("supplier_products", db.Values{"id": item, "brand": "456", "missing": true})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "brand_id": target})
	if _, e = suppliers.Items.WhereEq("id", item).Update(ctx, db.Values{"missing": false}); e != nil {
		t.Fatal(e)
	}
	move["from"], move["brand"] = "456", "123"
	admin.PostJSON(path+"/transfers", move)
	admin.AssertDatabaseHas("supplier_products", db.Values{"id": item, "brand": "456"})
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "CMC-ABC", "brand_id": target})
}
