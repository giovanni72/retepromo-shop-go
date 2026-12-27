package feature_test

import (
	"fmt"
	"strings"
	"testing"

	"app/database/factories"
	"app/internal/shopmodules"
	"app/services"
	"app/tests"
	"go.laravel.com/db"
)

const notesPath = "/admin/remo/instructions"

func TestRemoInstructionLifecycleAndApproval(t *testing.T) {
	c := tests.NewAdmin(t)
	owner := c.Create(factories.User.State(factories.Admin))
	admin := c.ActingAs(&owner)
	ctx := admin.Context()
	admin.Get(notesPath).AssertNotFound()
	services.From(ctx).AISearch = true
	admin.Get(notesPath).AssertOK().AssertInertia("Admin/Settings/RemoInstructions").AssertProp("revision", 0)
	admin.PostJSON(notesPath+"/interpret", map[string]any{"enabled": true, "text": strings.Repeat("x", 401), "section": "general"}).AssertUnprocessable()
	admin.PostJSON(notesPath+"/check", map[string]any{"draft": map[string]any{"section": "orders"}}).AssertUnprocessable()
	admin.PostJSON(notesPath+"/simulation", map[string]any{"area": "orders"}).AssertUnprocessable()
	admin.PostJSON(notesPath+"/vision", map[string]any{}).AssertUnprocessable()
	admin.PostJSON(notesPath+"/vision", map[string]any{"product": 1, "token": "absent"}).AssertStatus(409)
	admin.PutJSON(notesPath, map[string]any{}).AssertUnprocessable()
	for _, name := range []string{"Borracce", "Viaggi"} {
		admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": name}).AssertRedirect("/admin/catalog/references")
	}
	admin.WithoutRedirects().PostJSON(productsPath, catalogProductData("Borraccia", "borraccia")).AssertStatus(302)
	product := catalogID(t, admin, "catalog_products", "slug", "borraccia")
	target := catalogID(t, admin, "catalog_categories", "slug", "viaggi")
	const match = "/admin/remo/category-matches"
	preview := func() printPreview {
		return admin.PostJSON(match, map[string]any{"question": "Abbina categorie"}).AssertOK().JSON[printPreview]()
	}
	old := preview().Token
	draft := map[string]any{"text": "Per le borracce usa la categoria Viaggi", "enabled": true, "section": "categories", "revision": 0}
	plan := shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{{Line: 1, Area: "categories", Action: "assign", All: []string{"borracce"}, Targets: []string{"Viaggi"}}}}
	// Feature tests run the catalogue kernel alone. The real network test covers the coordinator and worker.
	compile := func() map[string]any {
		prompt := admin.PostJSON(notesPath+"/interpret", draft).AssertOK().JSON[shopmodules.InstructionPrompt]()
		return map[string]any{"draft": draft, "result": shopmodules.InstructionResult{Token: prompt.Token, Proof: plan.Proof(prompt.Key), Plan: plan}}
	}
	other := admin.NewBrowser().ActingAs(&owner)
	data := compile()
	other.PostJSON(notesPath+"/check", data).AssertStatus(409)
	plan.Rules[0].Targets[0] = "Borracce"
	admin.PostJSON(notesPath+"/check", data).AssertStatus(409)
	plan.Rules[0].Targets[0] = "Viaggi"
	checked := admin.PostJSON(notesPath+"/check", compile()).AssertOK().AssertJSONPath("rules.0.labels.0", "Viaggi").JSON[printPreview]()
	apply := map[string]any{"token": checked.Token}
	other.PutJSON(notesPath, apply).AssertStatus(409)
	admin.PostJSON(notesPath+"/simulation", map[string]any{"token": checked.Token, "area": "categories"}).AssertOK().AssertJSONPath("rows.0.before", "Borracce").AssertJSONPath("rows.0.after", "Viaggi")
	admin.AssertDatabaseCount("catalog_product_categories", 0)
	admin.AssertDatabaseCount("admin_remo_instructions", 0)
	saved := admin.PutJSON(notesPath, apply).AssertOK().JSON[struct {
		Revision int64 `json:"revision"`
	}]()
	admin.PutJSON(notesPath, apply).AssertStatus(409)
	admin.Get(notesPath).AssertOK().AssertProp("book.categories.enabled", true).AssertProp("history.0.text", draft["text"]).AssertProp("history.0.section", "categories")
	approval := map[string]any{"token": old, "confirm": true, "selected": []map[string]any{{"product": product}}}
	admin.PutJSON(match, approval).AssertStatus(409)
	review := admin.PostJSON(match, map[string]any{"question": "Abbina categorie"}).AssertOK().AssertJSONPath("rows.0.categories.0", target).AssertJSONPath("rows.0.instruction", draft["text"]).JSON[printPreview]()
	approval["token"] = review.Token
	receipt := admin.PutJSON(match, approval).AssertOK().JSON[printPreview]()
	admin.AssertDatabaseHas("catalog_product_categories", db.Values{"product_id": product, "category_id": target})
	draft["enabled"] = false
	draft["revision"] = saved.Revision
	off := admin.PostJSON(notesPath+"/check", map[string]any{"draft": draft}).AssertOK().JSON[printPreview]()
	admin.PutJSON(notesPath, map[string]any{"token": off.Token}).AssertOK()
	admin.DeleteJSON(match, map[string]any{"token": receipt.Undo, "confirm": true}).AssertOK()
	admin.Get(notesPath).AssertProp("book.categories.enabled", false).AssertProp("history.1.enabled", true)
	admin.PostJSON(match, map[string]any{"question": "Abbina categorie"}).AssertOK().AssertJSONMissingPath("rows.0.instruction")
}

func TestRemoInstructionPrintPriorityAndStaleDestination(t *testing.T) {
	shop, admin := configuredClients(t)
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()
	services.From(ctx).AISearch = true
	id := createPrintProduct(t, shop, admin, 25)
	code := catalogID(t, admin, "print_codes", "code", "A1")
	if _, err := db.Exec(ctx, "UPDATE catalog_products SET name='T-shirt di cotone' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	var revision int64
	activate := func(section, line string, rule shopmodules.InstructionRule) {
		draft := map[string]any{"section": section, "text": line, "enabled": true, "revision": revision}
		prompt := admin.PostJSON(notesPath+"/interpret", draft).AssertOK().JSON[shopmodules.InstructionPrompt]()
		plan := shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{rule}}
		check := admin.PostJSON(notesPath+"/check", map[string]any{"draft": draft, "result": shopmodules.InstructionResult{Token: prompt.Token, Plan: plan, Proof: plan.Proof(prompt.Key)}}).AssertOK().JSON[printPreview]()
		revision = admin.PutJSON(notesPath, map[string]any{"token": check.Token}).AssertOK().JSON[struct {
			Revision int64 `json:"revision"`
		}]().Revision
	}
	activate("general", "Verifica manualmente tutte le magliette", shopmodules.InstructionRule{Line: 1, Area: "both", Action: "review", All: []string{"magliette"}})
	preview := func() printPreview {
		return admin.PostJSON(fmt.Sprintf("%s?id=%d", printEndpoint, id), map[string]any{"question": "Abbina codici stampa"}).AssertOK().JSON[printPreview]()
	}
	manual := preview()
	if len(manual.Rows) != 1 || manual.Rows[0].Code != 0 {
		t.Fatal(manual)
	}
	admin.PostJSON("/admin/remo/print-analysis", map[string]any{"token": manual.Token, "product": id}).AssertUnprocessable()
	activate("printing", "Per le magliette di cotone usa A1", shopmodules.InstructionRule{Line: 1, Area: "printing", Action: "assign", All: []string{"magliette", "cotone"}, Targets: []string{"A1"}})
	if result := preview(); result.Rows[0].Code != code {
		t.Fatal(result)
	}
	if _, err := db.Exec(ctx, "UPDATE print_codes SET name='Diverso' WHERE id=?", code); err != nil {
		t.Fatal(err)
	}
	admin.Get(notesPath).AssertOK().AssertProp("stale.printing", true)
	if result := preview(); result.Rows[0].Code != 0 || !strings.Contains(result.Rows[0].Reason, "Destinazione cambiata") {
		t.Fatal(result)
	}
	admin.AssertDatabaseCount("product_print_codes", 0)
}

func TestRemoGarmentPreferencePreviewAndApproval(t *testing.T) {
	c := tests.NewAdmin(t)
	admin := c.ActingAs(new(c.Create(factories.User.State(factories.Admin))))
	services.From(admin.Context()).AISearch = true
	for _, name := range []string{"Polo uomo", "Polo donna"} {
		admin.PostJSON("/admin/catalog/references/categories", map[string]any{"name": name}).AssertRedirectContains("/admin/catalog/references")
	}
	for i, name := range []string{"Polo", "Polo donna", "Polo unisex", "Polo bambino", "Polo da lavoro", "Borraccia"} {
		slug := fmt.Sprintf("capo-%d", i)
		data := catalogProductData(slug, slug)
		data["name"] = name
		admin.WithoutRedirects().PostJSON(productsPath, data).AssertStatus(302)
	}
	const line = "quando sei indeciso per un indumento appartenenza di sesso tra uomo e donna, assegna a uomo"
	draft := map[string]any{"section": "general", "text": line, "enabled": true}
	prompt := admin.PostJSON(notesPath+"/interpret", draft).AssertOK().JSON[shopmodules.InstructionPrompt]()
	plan := shopmodules.InstructionPlan{Rules: []shopmodules.InstructionRule{{Line: 1, Area: "categories", Action: "prefer_menswear"}}}
	checked := admin.PostJSON(notesPath+"/check", map[string]any{"draft": draft, "result": shopmodules.InstructionResult{Token: prompt.Token, Plan: plan, Proof: plan.Proof(prompt.Key)}}).AssertOK().AssertJSONPath("rules.0.prefer_menswear", true).JSON[printPreview]()
	admin.PostJSON(notesPath+"/simulation", map[string]any{"token": checked.Token, "area": "categories"}).AssertOK().AssertJSONPath("affected", 1).AssertJSONPath("rows.0.after", "Polo uomo")
	const match = "/admin/remo/category-matches"
	req := map[string]any{"question": "Abbina categorie"}
	admin.PostJSON(match, req).AssertOK().AssertJSONMissingPath("rows.0.instruction")
	admin.PutJSON(notesPath, map[string]any{"token": checked.Token}).AssertOK()
	admin.PostJSON(match, req).AssertOK().AssertJSONPath("rows.0.instruction", line).AssertJSONMissingPath("rows.1.instruction").AssertJSONMissingPath("rows.2.instruction").AssertJSONMissingPath("rows.3.instruction")
	admin.AssertDatabaseCount("catalog_product_categories", 0)
}
