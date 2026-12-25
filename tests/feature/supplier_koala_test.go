package feature_test

import (
	sc "app/internal/supplierconnectors"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"app/database/factories"
	"app/internal/supplierconnectors/koala"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

func TestSupplierLogica(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	services.From(ctx).Suppliers = &gorFake{}
	const path = "/admin/suppliers"
	for id, src := range koala.Sources {
		admin.PostJSON(path+"/connections", map[string]any{"action": "save", "id": id, "name": src.Name, "active": true}).AssertRedirectContains("settings")
		admin.Get(path + "?supplier=" + id + "&tab=stock").AssertOK()
	}
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Logica", "slug": "logica", "active": true})
	brand := catalogID(t, admin, "catalog_brands", "name", "Logica")
	last := func(state string) int64 {
		t.Helper()
		r, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
		if e != nil || r.Supplier != "logica" || r.State != state {
			t.Fatalf("%v %+v", e, r)
		}
		return r.ID
	}
	upload := func(op string, qty int) {
		t.Helper()
		data := fmt.Sprintf("codice a barre;art. raggrup.;taglia;articolo;descrizione;qta confezione;disponibilita;link immagine;listino;sconto;qta cartone;aliquota\n123;OASI;38;OASI-38;Scarpa;2;%d,00;;72;64;6;22\n", qty)
		admin.Upload(path, url.Values{"action": {"start"}, "supplier": {"logica"}, "operation": {op}}, webtest.File{Field: "file", Name: "GIACENZE.csv", Content: []byte(data)}).AssertRedirectContains("supplier=logica")
	}
	confirm := func() {
		t.Helper()
		admin.PostJSON(path+"/controls", map[string]any{"action": "confirm", "supplier": "logica", "id": last("review")}).AssertRedirectContains("run=")
		last("completed")
	}
	upload("catalog", 27)
	last("completed")
	admin.PostJSON(path+"/brands", map[string]any{"supplier": "logica", "action": "brand", "brand": "Logica", "local": brand}).AssertRedirectContains("supplier=logica")
	upload("stock", 27)
	last("completed")
	admin.PostJSON(path, map[string]any{"supplier": "logica", "action": "start", "operation": "import", "options": map[string]any{"brand": "Logica", "tax_id": tax, "fields": []string{"variants", "prices", "stock", "description", "packs"}}}).AssertRedirectContains("run=")
	confirm()
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "LOG-OASI", "status": "draft", "minimum_quantity": 2, "packs": 2})
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "LOG-OASI-38", "stock": 27, "price_cents": 3162})
	upload("stock", 0)
	confirm()
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "LOG-OASI-38", "stock": 0, "price_cents": 3162})
}

type koalaImages struct{ gorFake }

func (g *koalaImages) SupplierFile(_ context.Context, in sc.FileRequest) ([]byte, error) {
	if !koala.ImageURL(in.Supplier, in.Image) || (in.Supplier != "socim" && len(in.Access.Credentials) != 0) {
		return nil, fmt.Errorf("immagine non autorizzata")
	}
	if in.Supplier == "socim" && (in.Access.Credentials["portal_user"] != "test" || in.Access.Credentials["portal_password"] != "test-pass" || len(in.Access.Credentials) != 2) {
		return nil, fmt.Errorf("accesso Socim non isolato")
	}
	var b bytes.Buffer
	e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 180, 180)))
	return b.Bytes(), e
}
func TestSupplierKoalaArchives(t *testing.T) {
	dir := os.Getenv("KOALA_CATALOG_DIR")
	if dir == "" {
		t.Skip("Listini di prova Koala")
	}
	for _, id := range slices.Sorted(maps.Keys(koala.CatalogFiles())) {
		t.Run(id, func(t *testing.T) {
			c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
			u := c.Create(factories.User.State(factories.Admin))
			admin := c.ActingAs(&u)
			ctx := admin.Context()
			services.From(ctx).Suppliers = &koalaImages{}
			const path = "/admin/suppliers"
			data, e := os.ReadFile(filepath.Join(dir, id))
			if e != nil {
				t.Fatal(e)
			}
			src := koala.Sources[id]
			card := map[string]any{"action": "save", "id": id, "name": src.Name, "active": true}
			if id == "socim" {
				card["config"] = sc.Config{API: koala.Remotes[id].Endpoint, Portal: sc.SocimPortal}
				card["secrets"] = map[string]string{"portal_user": "test", "portal_password": "test-pass", "api_user": "fake", "api_password": "fake", "company": "example", "customer": "example"}
			}
			admin.PostJSON(path+"/connections", card).AssertRedirectContains("settings")
			last := func(state string) int64 {
				t.Helper()
				r, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
				if e != nil || r.Supplier != id || r.State != state {
					t.Fatalf("%v %+v", e, r)
				}
				return r.ID
			}
			admin.Upload(path, url.Values{"action": {"start"}, "supplier": {id}, "operation": {"catalog"}, "options[discount]": {"0"}}, webtest.File{Field: "file", Name: id + ".data", Content: data}).AssertRedirectContains("run=")
			last("completed")
			selection := suppliers.Items.WhereEq("supplier", id).WhereEq("problem", "").WhereRaw("jsonb_array_length(data->'Variants') between 1 and 75")
			fields := []string{"variants", "prices", "description", "packs", "images"}
			var stock map[string]int64
			if root := os.Getenv("KOALA_PAIRED_DIR"); root != "" && src.File != "" {
				b, err := os.ReadFile(filepath.Join(root, id))
				if err != nil {
					t.Fatal(err)
				}
				stock, err = koala.Stock(id, bytes.NewReader(b))
				if err != nil {
					t.Fatal(err)
				}
				admin.Upload(path, url.Values{"action": {"start"}, "supplier": {id}, "operation": {"stock"}}, webtest.File{Field: "file", Name: src.File, Content: b}).AssertRedirectContains("run=")
				last("completed")
				fields = append(fields, "stock")
				selection = selection.WhereRaw("NOT EXISTS(SELECT FROM jsonb_array_elements(data->'Variants') x WHERE NOT EXISTS(SELECT FROM supplier_values s WHERE s.supplier=supplier_products.supplier AND s.sku=x->>'SKU' AND s.stock IS NOT NULL))")
			}
			if id != "socim" {
				selection = selection.WhereRaw("jsonb_array_length(data->'Images')>0")
			}
			item, e := selection.OrderBy("model").First[suppliers.Item](ctx)
			if e != nil {
				t.Fatal(e)
			}
			t.Log(item.Model, len(item.Data.V.Variants))
			admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "LocalTest", "slug": "localtest", "active": true})
			brand := catalogID(t, admin, "catalog_brands", "name", "LocalTest")
			tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
			admin.PostJSON(path+"/brands", map[string]any{"supplier": id, "action": "brand", "brand": item.Brand, "local": brand}).AssertRedirectContains("supplier=" + id)
			admin.PostJSON(path, map[string]any{"supplier": id, "action": "start", "operation": "import", "options": map[string]any{"brand": item.Brand, "ids": []int64{item.ID}, "tax_id": tax, "fields": fields}}).AssertRedirectContains("run=")
			run := last("review")
			msg, e := db.SelectOne[string](ctx, "select state||':'||message from supplier_changes where run_id=?", run)
			if e != nil || !strings.HasPrefix(msg, "ready:") {
				t.Fatal(e, msg)
			}
			admin.AssertDatabaseMissing("catalog_products", db.Values{"model": item.Model})
			admin.PostJSON(path+"/controls", map[string]any{"action": "confirm", "supplier": id, "id": run}).AssertRedirectContains("run=")
			last("completed")
			admin.AssertDatabaseHas("catalog_products", db.Values{"model": item.Model, "status": "draft", "minimum_quantity": max(1, item.Data.V.Minimum), "packs": item.Data.V.Packs})
			if len(item.Data.V.Images) > 0 {
				admin.AssertDatabaseHas("supplier_images", db.Values{"supplier": id, "path": item.Data.V.Images[0]})
				linked, err := db.SelectOne[bool](ctx, "select media_id is not null from catalog_products where model=?", item.Model)
				if err != nil || !linked {
					t.Fatal("immagine principale non collegata", err)
				}
			}
			for _, v := range item.Data.V.Variants {
				if stock != nil {
					q, ok := stock[v.SKU]
					if !ok {
						t.Fatal(v.SKU)
					}
					admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": v.SKU, "stock": q})
				}
				admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": v.SKU, "price_cents": (v.Net*12200 + 500000) / 1000000})
			}
		})
	}
}
