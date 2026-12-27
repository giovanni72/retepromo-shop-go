package feature_test

import (
	"fmt"
	"testing"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/modules/product-configurator/rules"
	"app/services"
	"app/support/customization"
	"app/tests"
	"go.laravel.com/db"
)

const printEndpoint = "/admin/remo/print-matches"

type printPreview struct {
	Message struct {
		Thread string `json:"thread"`
	} `json:"message"`
	Token string `json:"token"`
	Undo  string `json:"undo"`
	Rows  []struct {
		ID      int64  `json:"id"`
		Code    int64  `json:"code_id"`
		Blocked bool   `json:"blocked"`
		Reason  string `json:"reason"`
	} `json:"rows"`
}

func TestRemoPrintConfirmationAndUndo(t *testing.T) {
	shop, admin := configuredClients(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	id := createPrintProduct(t, shop, admin, 25)
	code := catalogID(t, admin, "print_codes", "code", "A1")
	if _, err := db.Table("catalog_products").WhereEq("id", id).Update(ctx, db.Values{"name": "Classic T-Shirt"}); err != nil {
		t.Fatal(err)
	}
	plain := catalogProductData("semplice", "ALTRO")
	admin.WithoutRedirects().PostJSON(productsPath, plain).AssertStatus(302)
	query := map[string]any{"question": "Abbina i codici di stampa"}
	admin.WithHeader("X-Configurator-Version", "stale").PostJSON(printEndpoint, query).AssertStatus(409)
	admin.PostJSON(printEndpoint+"?selection=bad", query).AssertStatus(422)
	admin.PostJSON(printEndpoint+"?print_code_id=1", query).AssertStatus(422)
	all := admin.PostJSON(printEndpoint, query).AssertOK().JSON[printPreview]()
	if len(all.Rows) != 2 || all.Rows[0].ID != id || all.Rows[0].Code != code || !all.Rows[1].Blocked || all.Token == "" {
		t.Fatal(all)
	}
	admin.AssertDatabaseCount("product_print_codes", 0)
	admin.GetJSON("/admin/remo/overview").AssertOK().AssertJSONPath("counts.unprinted", 2).AssertJSONPath("match_print", true)
	admin.GetJSON("/admin/remo/references").AssertOK().AssertJSONPath("printCodes.0.id", code)
	preview := func() string {
		return admin.PostJSON(fmt.Sprintf("%s?selection=%d", printEndpoint, id), query).AssertOK().AssertJSONPath("rows.0.code_id", code).JSON[printPreview]().Token
	}
	selection := map[string]any{"product": id}
	apply := map[string]any{"confirm": true, "token": all.Token, "selected": []map[string]any{selection}}
	admin.PutJSON("/admin/remo/category-matches", apply).AssertStatus(409)
	admin.PostJSON("/admin/remo/print-analysis", map[string]any{"token": all.Token, "product": id}).AssertStatus(422)
	selection["product"] = all.Rows[1].ID
	selection["override"] = code
	admin.PutJSON(printEndpoint, apply).AssertStatus(422)
	selection["product"] = id
	selection["override"] = 9999999
	apply["token"] = preview()
	admin.PutJSON(printEndpoint, apply).AssertStatus(422)
	selection["override"] = 0
	apply["token"] = preview()
	other := withRulesVersion(admin.NewBrowser().ActingAs(&owner))
	other.PutJSON(printEndpoint, apply).AssertStatus(409)
	apply["confirm"] = false
	admin.PutJSON(printEndpoint, apply).AssertStatus(422)
	apply["confirm"] = true
	receipt := admin.PutJSON(printEndpoint, apply).AssertOK().AssertJSONPath("count", 1).JSON[printPreview]()
	admin.GetJSON("/admin/remo/overview?print_code_id=-1").AssertOK().AssertJSONPath("counts.unprinted", 1).AssertJSONPath("counts.total", 1).AssertJSONPath("match_print", false)
	if receipt.Undo == "" {
		t.Fatal("missing undo")
	}
	admin.PutJSON(printEndpoint, apply).AssertStatus(409)
	admin.AssertDatabaseHas("product_print_codes", db.Values{"product_id": id, "code_id": code, "minimum": 1})
	shop.Get("/products/maglia-stampa/customizations?quantity=5").AssertOK().AssertJSONPath("offers.0.tier_minimum", 1)
	admin.PostJSON(printEndpoint+"?model=MAGLIA", query).AssertOK().AssertJSONPath("token", "")
	undo := map[string]any{"token": receipt.Undo, "confirm": true}
	admin.DeleteJSON(printEndpoint, undo).AssertOK()
	admin.GetJSON("/admin/remo/overview").AssertOK().AssertJSONPath("counts.unprinted", 2)
	admin.DeleteJSON(printEndpoint, undo).AssertStatus(409)
	admin.AssertDatabaseCount("product_print_codes", 0)
	apply["token"] = preview()
	if _, err := db.Exec(ctx, "UPDATE print_codes SET name='Nuova descrizione' WHERE id=?", code); err != nil {
		t.Fatal(err)
	}
	admin.PutJSON(printEndpoint, apply).AssertStatus(409)
	admin.AssertDatabaseCount("product_print_codes", 0)
	review := admin.PostJSON(printEndpoint+"?model=MAGLIA", query).AssertOK().JSON[printPreview]()
	if len(review.Rows) != 1 || review.Rows[0].Code != 0 {
		t.Fatal(review)
	}
	admin.PostJSON("/admin/remo/print-analysis", map[string]any{"token": review.Token, "product": id}).AssertOK().AssertJSONPath("input.printing", true)
	apply["token"] = review.Token
	selection["override"] = code
	undo["token"] = admin.PutJSON(printEndpoint, apply).AssertOK().JSON[printPreview]().Undo
	combo := catalogID(t, admin, "print_combinations", "code_id", code)
	if err := db.Table("product_print_exclusions").Insert(ctx, db.Values{"product_id": id, "code_id": code, "combination_id": combo}); err != nil {
		t.Fatal(err)
	}
	admin.DeleteJSON(printEndpoint, undo).AssertStatus(409)
	admin.AssertDatabaseCount("product_print_exclusions", 1)
}

func TestRemoPrintAvailability(t *testing.T) {
	c := tests.NewAdmin(t)
	admin := c.ActingAs(new(c.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	input := map[string]any{"question": "Abbina codici stampa"}
	admin.PostJSON(printEndpoint, input).AssertStatus(404)
	shop, client := configuredClients(t)
	client = client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	ctx := client.Context()
	services.From(ctx).AISearch = true
	id := createPrintProduct(t, shop, client, 10)
	if _, err := db.Exec(ctx, "UPDATE print_codes SET active=false WHERE code!='A1'"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM print_prices WHERE tier_id=(SELECT id FROM print_tiers WHERE minimum=10)"); err != nil {
		t.Fatal(err)
	}
	client.PostJSON(printEndpoint, input).AssertOK().AssertJSONPath("token", "")
	client.PutJSON("/admin/remo/settings", map[string]any{"enabled": false}).AssertOK()
	client.PostJSON(printEndpoint, input).AssertForbidden()
	client.PostJSON("/admin/remo/print-analysis", map[string]any{"token": "x", "product": id}).AssertForbidden()
}

func TestRemoPrintPartialApprovalAndConcurrentChanges(t *testing.T) {
	_, admin := configuredClients(t)
	admin = admin.ActingAs(new(admin.Create(factories.User.State(factories.Admin))))
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE print_codes SET code='LOCALX',name='Polo e Felpe' WHERE code='A2'")
	code := catalogID(t, admin, "print_codes", "code", "LOCALX")
	exec("UPDATE print_codes SET active=false WHERE code='A3'")
	exec(`INSERT INTO catalog_products(name,model,slug) VALUES ('Felpa','X1','felpa'),('Polo','X2','polo')`)
	exec(`INSERT INTO catalog_options(name) VALUES ('Taglia')`)
	exec(`INSERT INTO catalog_option_values(option_id,name) SELECT id,'M' FROM catalog_options WHERE name='Taglia'`)
	exec(`INSERT INTO catalog_product_options(product_id,option_id,position) SELECT p.id,o.id,1 FROM catalog_products p,catalog_options o WHERE o.name='Taglia'`)
	exec(`INSERT INTO catalog_variants(product_id,sku,value_ids,price_cents,active,stock)
 SELECT p.id,p.model || '-M',jsonb_build_array(v.id),100,true,3 FROM catalog_products p,catalog_option_values v WHERE v.name='M'`)
	first := catalogID(t, admin, "catalog_products", "slug", "felpa")
	last := catalogID(t, admin, "catalog_products", "slug", "polo")
	preview := func() string {
		t.Helper()
		return admin.PostJSON(printEndpoint, map[string]any{"question": "Abbina codici stampa"}).AssertOK().AssertJSONCount("rows", 2).AssertJSONPath("rows.0.code_id", code).AssertJSONPath("rows.1.code_id", code).JSON[printPreview]().Token
	}
	selected := []map[string]any{{"product": first}, {"product": last}}
	apply := map[string]any{"confirm": true, "token": preview(), "selected": selected}
	exec("UPDATE print_prices SET unit_cents=unit_cents+1 WHERE combination_id IN (SELECT id FROM print_combinations WHERE code_id=?)", code)
	admin.PutJSON(printEndpoint, apply).AssertStatus(409)
	apply["token"] = preview()
	exec("UPDATE catalog_products SET revision=revision+1 WHERE id=?", last)
	admin.PutJSON(printEndpoint, apply).AssertStatus(409)
	admin.AssertDatabaseCount("product_print_codes", 0)
	apply["token"] = preview()
	apply["selected"] = selected[:1]
	done := admin.PutJSON(printEndpoint, apply).AssertOK().AssertJSONPath("message.remaining", fmt.Sprintf("print:%d", last)).JSON[printPreview]()
	admin.AssertDatabaseHas("product_print_codes", db.Values{"product_id": first, "code_id": code})
	admin.AssertDatabaseMissing("product_print_codes", db.Values{"product_id": last})
	admin.Get("/admin/remo/messages").AssertJSONPath("messages.0.remaining", fmt.Sprintf("print:%d", last))
	progress := map[string]any{"thread": done.Message.Thread, "previous": done.Undo, "question": "Abbina codici stampa"}
	admin.PostJSON(fmt.Sprintf("%s?selection=%d", printEndpoint, first), progress).AssertStatus(422)
	residual := fmt.Sprintf("%s?selection=%d", printEndpoint, last)
	svc := services.From(ctx)
	original, engine := svc.ModuleConfigurator, svc.Configurator
	updated, _ := rulesSocketForDigest(t, shopmodules.Digest([]byte("updated rules")), rules.Evaluate)
	svc.ModuleConfigurator, svc.Configurator = updated, customization.External(updated)
	withRulesVersion(admin).PostJSON(residual, progress).AssertStatus(409)
	svc.ModuleConfigurator, svc.Configurator = original, engine
	admin.PostJSON(residual, progress).AssertOK().AssertJSONCount("rows", 1).AssertJSONPath("rows.0.id", last)
	admin.AssertDatabaseMissing("product_print_codes", db.Values{"product_id": last})
	exec("UPDATE product_print_codes SET minimum=10 WHERE product_id=?", first)
	admin.DeleteJSON(printEndpoint, map[string]any{"confirm": true, "token": done.Undo}).AssertStatus(409)
	admin.AssertDatabaseHas("product_print_codes", db.Values{"product_id": first, "minimum": 10})
}
