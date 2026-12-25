package feature_test

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/url"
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
	"go.laravel.com/webtest"
)

type innovaFake struct {
	camacFixture
	qty string
}

func (f *innovaFake) Innova(_ context.Context, r sc.InnovaRequest) ([]byte, error) {
	if r.Access.Supplier != "innova" || r.Access.Endpoint != sc.InnovaFTP || len(r.Access.Credentials) != 2 || r.Access.Credentials["transfer_password"] != "test-password" {
		return nil, fmt.Errorf("accesso")
	}
	switch r.Resource {
	case "colors":
		return []byte("COGI;Gildan;10;Blue\nCOGI;Gildan;20;Red\n"), nil
	case "descriptions":
		return []byte("GL10,,Tessuto,Cotone\n"), nil
	case "stock":
		row := make([]string, 30)
		row[0], row[1], row[27], row[28] = "GL10", "10", f.qty, "7XXXL"
		line := func() string { return `"` + strings.Join(row, `","`) + `"` + "\n" }
		data := line()
		row[0], row[28] = "GL20", "N/D"
		data += line()
		row[1] = "20"
		return []byte(data + line()), nil
	}
	return nil, fmt.Errorf("risorsa")
}

func TestSupplierInnova(t *testing.T) {
	c := tests.NewAdmin(t, laraveltest.Env(map[string]string{"APP_KEY": crypt.GenerateKey(crypt.AES256CBC)}))
	u := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&u)
	ctx := admin.Context()
	api := &innovaFake{qty: "22"}
	services.From(ctx).Suppliers = api
	const path = "/admin/suppliers"
	admin.PostJSON(path+"/connections", map[string]any{"action": "save", "id": "innova", "active": true, "name": "Innova", "config": map[string]any{"protocol": "ftp", "host": "ftp.innovaspa.it", "port": 21, "portal": sc.InnovaPortal}, "secrets": map[string]string{"transfer_user": "account", "transfer_password": "test-password", "portal_password": "other"}}).AssertRedirectContains("settings")
	var excel bytes.Buffer
	writer := zip.NewWriter(&excel)
	sheet, err := writer.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = sheet.Write([]byte(`<worksheet><sheetData><row><c r="A1"><is><t>Gildan</t></is></c><c r="B1"><is><t>GL10</t></is></c><c r="C1"/><c r="D1"><is><t>B</t></is></c><c r="E1"><v>1</v></c><c r="F1"><v>7.48</v></c></row><row><c r="A2"><is><t>Gildan</t></is></c><c r="B2"><is><t>GL20</t></is></c><c r="C2"/><c r="D2"><is><t>B</t></is></c><c r="E2"><v>1</v></c><c r="F2"><v>7.92</v></c></row></sheetData></worksheet>`))
	if err != nil || writer.Close() != nil {
		t.Fatal("xlsx")
	}
	admin.Upload(path, url.Values{"action": {"start"}, "supplier": {"innova"}, "operation": {"catalog"}, "options[brand]": {"Gildan"}}, webtest.File{Field: "file", Name: "listino.csv", Content: []byte("Marca,Codice articolo,Codice variante,Descrizione articolo - variante,Colorazione,Scaglione,Prezzo\nGildan,GL10,10;7XXXL,Felpa Blue-XXXL,B,1,7.48\nGildan,GL20,10,Coperta Blue-ND,B,1,7.92\nGildan,GL20,20,Coperta Red-ND,B,1,7.92\n")}, webtest.File{Field: "workbook", Name: "listino.xlsx", Content: excel.Bytes()}).AssertRedirectContains("supplier=innova")
	last := func(state string) int64 {
		t.Helper()
		r, e := suppliers.Runs.OrderByDesc("id").First[suppliers.Run](ctx)
		if e != nil || r.State != state || r.Supplier != "innova" {
			t.Fatalf("%v %+v", e, r)
		}
		return r.ID
	}
	catalogRun := last("completed")
	if data, err := suppliers.File(ctx, catalogRun, "innova.xlsx"); err != nil || !bytes.Equal(data, excel.Bytes()) {
		t.Fatal("allegato Excel assente", err)
	}
	admin.Get(path+"?tab=catalog&supplier=innova").AssertOK().AssertProp("counts.Variants", 3).AssertProp("items.0.model", "INV-GL10").AssertDontSee("test-password")
	admin.Get(path).AssertProp("counts.Variants", 0)
	admin.PostJSON("/admin/catalog/references/brands", map[string]any{"name": "Gildan", "slug": "gildan", "active": true})
	brand := catalogID(t, admin, "catalog_brands", "name", "Gildan")
	tax := catalogID(t, admin, "catalog_tax_classes", "name", "IVA 22% · IT")
	admin.PostJSON(path+"/brands", map[string]any{"supplier": "innova", "action": "brand", "brand": "Gildan", "local": brand}).AssertRedirectContains("supplier=innova")
	run := func(op, state string) int64 {
		admin.PostJSON(path, map[string]any{"supplier": "innova", "action": "start", "operation": op, "options": map[string]any{"brand": "Gildan", "tax_id": tax, "fields": []string{"stock", "prices", "variants"}}}).AssertRedirectContains("supplier=innova")
		return last(state)
	}
	run("stock", "completed")
	id := run("import", "review")
	admin.Get(fmt.Sprintf("%s?tab=history&supplier=innova&run=%d&filter=error", path, id)).AssertOK().AssertProp("total", 0)
	admin.Get(fmt.Sprintf("%s?tab=history&run=%d", path, id)).AssertNotFound()
	confirm := func(id int64) {
		admin.PostJSON(path+"/controls", map[string]any{"supplier": "innova", "action": "confirm", "id": id}).AssertRedirectContains("run=")
		last("completed")
	}
	confirm(id)
	admin.AssertDatabaseHas("catalog_products", db.Values{"model": "INV-GL20", "status": "draft"})
	for _, sku := range []string{"INV-GL20-10", "INV-GL20-20"} {
		admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": sku, "stock": 22})
	}
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "INV-GL10-10-XXXL", "stock": 22})
	if _, err := db.Exec(ctx, "UPDATE catalog_variants SET price_cents=1234 WHERE sku='INV-GL10-10-XXXL'"); err != nil {
		t.Fatal(err)
	}
	api.qty = "0"
	confirm(run("stock", "review"))
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "INV-GL10-10-XXXL", "stock": 0})
	run("import", "completed")
	admin.AssertDatabaseHas("catalog_variants", db.Values{"sku": "INV-GL10-10-XXXL", "price_cents": 1234, "stock": 0})
	admin.PostJSON(path+"/profiles", map[string]any{"supplier": "innova", "action": "profile", "name": "Innova", "operation": "stock", "frequency": 360, "automatic": true}).AssertRedirectContains("schedule")
	if _, e := suppliers.Profiles.WhereEq("supplier", "innova").Update(ctx, db.Values{"next_at": db.Raw("now()-interval '1 minute'")}); e != nil {
		t.Fatal(e)
	}
	if e := suppliers.Schedule(ctx); e != nil {
		t.Fatal(e)
	}
	last("queued")
}
