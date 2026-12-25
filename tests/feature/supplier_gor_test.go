package feature_test

import (
	"app/database/factories"
	sc "app/internal/supplierconnectors"
	"app/internal/supplierconnectors/gor"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"bytes"
	"context"
	"fmt"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
	"image"
	"image/png"
	"net/url"
	"testing"
)

type gorFake struct {
	camacFixture
	qty int
}

func (g *gorFake) Gor(_ context.Context, in sc.GorRequest) ([]byte, error) {
	p := in.Access
	if in.Image != "" {
		if len(p.Credentials) != 0 || !gor.ImageURL(in.Image) {
			return nil, fmt.Errorf("accesso immagini")
		}
		var b bytes.Buffer
		e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 180, 180)))
		return b.Bytes(), e
	}
	if p.Endpoint != gor.Lookup(p.Supplier).Endpoint || p.Credentials["api_user"] != p.Supplier || p.Credentials["api_password"] != "gor-secret" {
		return nil, fmt.Errorf("credenziali errate")
	}
	extra := ""
	if g.qty > 0 {
		extra = p.Supplier + ";OLD;40\n"
	}
	return []byte(fmt.Sprintf("BRAND;PRODUCTCODE;STOCK\nroly;CQ12340001;%d\nstamina;AB12340001;%d\n", g.qty, g.qty) + extra), nil
}

func TestSupplierGorLifecycle(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := &gorFake{}
	services.From(ctx).Suppliers = api
	const path = "/admin/suppliers"
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	for _, id := range []string{"roly", "stamina"} {
		source := gor.Lookup(id)
		api.qty = 12
		model, sku, size := "CC1234", "CQ12340001", "XL"
		columns := "GENDER;UNITSPACK;UNITSBOX;PRICE UNIT;PRICE PACK;PRICE BOX"
		prices := "Unisex;10;50;2.50;2.30;2.10"
		if id == "stamina" {
			model, sku, size = "AB1234", "AB12340001", "UNICO"
			columns = "PRICE < 500 UNITS;PRICE FROM 500 TO 1999 UNITS;PRICE FROM 2000 TO 4999 UNITS;PRICE >= 5000 UNITS"
			prices = "2.50;2.30;2.10;1.90"
		}
		admin.PostJSON(path+"/connections", map[string]any{"action": "save", "id": id, "name": source.Brand, "active": true, "config": map[string]string{"api": source.Endpoint}, "secrets": map[string]string{"api_user": id, "api_password": "gor-secret"}}).AssertRedirectContains("settings")
		admin.Get(path + "?supplier=" + id + "&tab=settings").AssertOK().AssertDontSee("gor-secret")
		last := func(state string) int64 {
			t.Helper()
			r, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
			if e != nil || r.Supplier != id || r.State != state {
				t.Fatalf("%v %+v", e, r)
			}
			return r.ID
		}
		upload := func(op, values string) {
			t.Helper()
			data := "PRODUCTCODE;MODELCODE;MODELNAME;DESCRIPTION;COMPOSITION;OBSERVATION;MEASURES;SIZE;COLOR;COLORCODE;PRODUCTIMAGE;MODELIMAGE;ISOUTLET;MIN_ORDER_QTY;STEP_ORDER_QTY;EANCODE;" + columns + "\n" + sku + ";" + model + ";Test;Descrizione;Cotone;;;" + size + ";BLU;01;https://static.gorfactory.es/images/models/1/test.jpg;https://static.gorfactory.es/images/models/1/main.jpg;0;10;5;123;" + values + "\n"
			admin.Upload(path, url.Values{"action": {"start"}, "supplier": {id}, "operation": {op}, "options[brand]": {source.Brand}}, webtest.File{Field: "file", Name: "master.csv", Content: []byte(data)}).AssertRedirectContains("supplier=" + id)
		}
		upload("catalog", prices)
		last("completed")
		admin.Get(path+"?supplier="+id+"&tab=catalog").AssertProp("counts.Variants", 1).AssertProp("items.0.model", source.Prefix+model)
		admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": source.Brand, "slug": id, "active": true})
		brand := catalogID(t, admin, "catalog_brands", "name", source.Brand)
		admin.PostJSON(path+"/brands", map[string]any{"supplier": id, "action": "brand", "brand": source.Brand, "local": brand}).AssertRedirectContains("supplier=" + id)
		run := func(op, state string) int64 {
			t.Helper()
			admin.PostJSON(path, map[string]any{"supplier": id, "action": "start", "operation": op, "options": map[string]any{"brand": source.Brand, "tax_id": tax, "fields": []string{"prices", "stock", "description", "images", "variants", "packs"}}}).AssertRedirectContains("run=")
			return last(state)
		}
		confirm := func(r int64) {
			t.Helper()
			admin.PostJSON(path+"/controls", map[string]any{"supplier": id, "action": "confirm", "id": r}).AssertRedirectContains("run=")
			last("completed")
		}
		run("stock", "completed")
		admin.AssertDatabaseHas("supplier_values", db.Values{"supplier": id, "sku": source.Prefix + "OLD", "stock": 40})
		preview := run("import", "review")
		admin.AssertDatabaseMissing("catalog_products", db.Values{"model": source.Prefix + model})
		confirm(preview)
		admin.AssertDatabaseHas("catalog_products", db.Values{"model": source.Prefix + model, "status": "draft", "minimum_quantity": 10, "packs": 5})
		admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": source.Prefix + sku, "stock": 12, "price_cents": 305})
		admin.AssertDatabaseHas("supplier_images", db.Values{"supplier": id, "path": "https://static.gorfactory.es/images/models/1/test.jpg"})
		api.qty = 0
		confirm(run("stock", "review"))
		admin.AssertDatabaseMissing("supplier_values", db.Values{"supplier": id, "sku": source.Prefix + "OLD", "stock": 40})
		admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": source.Prefix + sku, "stock": 0})
		if id == "roly" {
			upload("prices", "Unisex;10;50;3;2;1")
		} else {
			upload("prices", "3;2;1;0.80")
		}
		confirm(last("review"))
		admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": source.Prefix + sku, "stock": 0, "price_cents": 366})
		run("stock", "completed")
	}
}
