package feature_test

import (
	"app/database/factories"
	"app/internal/supplierconnectors/camac"
	"app/services"
	"app/support/suppliers"
	"app/tests"
	"context"
	"encoding/json"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"os"
	"strings"
	"testing"
)

type liveCamac struct {
	camacFixture
	keys [2]string
}

func (l liveCamac) Fetch(ctx context.Context, r camac.Request) ([]byte, error) {
	if r.Operation != "image" {
		r.Token = l.keys[0]
	}
	if r.Operation == "stock" {
		r.Token = l.keys[1]
	}
	return camac.Fetch(ctx, r)
}

// Only Camac reads use the real service. Catalogue changes stay in the test database.
func TestSupplierLive(t *testing.T) {
	if os.Getenv("CAMAC_READ_ONLY") != "1" {
		t.Skip("prova Camac su richiesta")
	}
	var api liveCamac
	if json.NewDecoder(os.Stdin).Decode(&api.keys) != nil || api.keys[0] == "" || api.keys[1] == "" {
		t.Fatal("credenziali assenti")
	}
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	services.From(ctx).Suppliers = api
	admin.PostJSON("/admin/suppliers/settings", map[string]any{"action": "settings", "name": "Camac", "active": true, "token": "fixture-token"}).AssertRedirectContains("/admin/suppliers")
	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Atlantis", "slug": "atlantis", "active": true}).AssertRedirectContains("/admin/catalog/references")
	brand := catalogID(t, admin, "catalog_brands", "name", "Atlantis")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	run := func(op string, o suppliers.Options) {
		t.Helper()
		var file []byte
		if op == "prices" {
			b, e := os.ReadFile(os.Getenv("CAMAC_PRICE_FILE"))
			check(e)
			file = b
		}
		id, e := suppliers.Start(ctx, u.ID, op, o, file, false)
		check(e)
		for range 500 {
			more, e := suppliers.Step(ctx, id)
			check(e)
			if more {
				continue
			}
			r, e := suppliers.Runs.Find[suppliers.Run](ctx, id)
			check(e)
			t.Log(op, r.State, r.Message)
			if r.State == "review" && r.Total > 0 {
				check(suppliers.Control(ctx, id, "confirm"))
				continue
			}
			if r.State != "completed" {
				msgs, e := suppliers.Changes.WhereEq("run_id", id).WhereEq("state", "error").Select("message").Get[string](ctx)
				check(e)
				if op == "import" && r.State == "partial" && len(msgs) > 0 {
					for _, msg := range msgs {
						if !strings.HasPrefix(msg, "Prezzo mancante per ") {
							t.Fatal(msg)
						}
					}
					t.Log("Esclusi correttamente per prezzo assente", msgs)
					return
				}
				t.Fatal(msgs)
			}
			return
		}
		t.Fatal("lotto non concluso")
	}
	o := suppliers.Options{Brand: "379420", TaxID: catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT"), Fields: []string{"name", "prices", "variants", "stock", "description", "packs"}}
	run("brands", o)
	_, e := suppliers.Brands.WhereEq("code", o.Brand).Update(ctx, db.Values{"brand_id": brand})
	check(e)
	run("catalog", o)
	run("stock", o)
	if os.Getenv("CAMAC_PRICE_FILE") != "" {
		run("prices", o)
	}
	run("import", o)
	n, e := suppliers.Links.Count(ctx)
	check(e)
	v, e := db.Table("catalog_variants").WhereRaw("sku LIKE 'CMC-%' AND stock>0").Count(ctx)
	check(e)
	t.Log("collegamenti", n, "varianti disponibili", v)
	if n == 0 || v == 0 {
		t.Fatal("importazione incompleta")
	}
	variants, e := db.Table("catalog_variants").WhereRaw("sku LIKE 'CMC-%'").Count(ctx)
	check(e)
	t.Log("varianti importate", variants)
	o.Limit = 1
	run("images", o)
	images, e := db.Table("supplier_images").Count(ctx)
	check(e)
	t.Log("immagini registrate", images)
	if images == 0 {
		t.Fatal("nessun media registrato")
	}
}
