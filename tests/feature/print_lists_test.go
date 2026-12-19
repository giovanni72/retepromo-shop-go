package feature_test

import (
	"app/database/factories"
	"app/tests"
	"fmt"
	"go.laravel.com/db"
	"testing"
)

const printBase = "/admin/catalog/customizations"

func TestPrintSharedLists(t *testing.T) {
	client := tests.NewAdmin(t)
	useRulesSocket(t, client)
	client = withRulesVersion(client)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	tier := catalogID(t, admin, "print_tiers", "minimum", 1)
	rate := map[string]any{"tier_id": tier, "unit": "1,25", "setup": "8"}
	tierVersion := admin.Get(printBase + "/lists").Prop[string]("tierVersion")
	list := map[string]any{"tier_version": tierVersion, "currency": "EUR", "price_mode": "inclusive", "name": "Standard", "code": "ser", "rates": []any{rate}, "guaranteed_quantity": 3, "guaranteed": "12"}
	admin.PostJSON(printBase+"/lists", list).AssertRedirect(printBase + "/lists")
	id := catalogID(t, admin, "print_lists", "code", "SER")
	path := fmt.Sprintf("%s/lists/%d", printBase, id)
	admin.PostJSON(printBase+"/lists", list).AssertUnprocessable()
	admin.Get(printBase+"/lists").AssertProp("lists.0.prices.0.unit_cents", 125)
	rows, err := db.Select[struct{ ID, CodeID int64 }](admin.Context(), "SELECT DISTINCT ON (code_id) id,code_id FROM print_combinations ORDER BY code_id,id LIMIT 2")
	if err != nil || len(rows) != 2 {
		t.Fatal(err)
	}
	link := map[string]any{"tier_version": tierVersion, "confirmed_loss": 1, "currency": "EUR", "price_mode": "inclusive", "list_id": id, "action": "link"}
	for i, row := range rows {
		link["code_id"], link["id"], link["list_revision"] = row.CodeID, row.ID, i
		if i == 0 {
			link["confirmed_loss"] = 0
			admin.PostJSON(printBase+"/assignments", link).AssertUnprocessable().AssertInvalid("confirmed_loss")
			admin.AssertDatabaseHas("print_combinations", db.Values{"id": row.ID, "list_id": nil, "revision": 0})
			link["confirmed_loss"] = 1
		}
		admin.PostJSON(printBase+"/assignments", link).AssertRedirect(fmt.Sprintf("%s/matrix?code=%d", printBase, row.CodeID))
		admin.AssertDatabaseHas("print_combinations", db.Values{"id": row.ID, "list_id": id, "guaranteed_cents": 1200})
	}
	rate["unit"] = "2"
	admin.PutJSON(path, list).AssertUnprocessable()
	list["revision"] = 2
	admin.PutJSON(path, list).AssertRedirect(printBase + "/lists")
	for _, row := range rows {
		admin.AssertDatabaseHas("print_prices", db.Values{"combination_id": row.ID, "unit_cents": 200, "setup_cents": 800})
	}
	link["action"], link["revision"] = "detach", 2
	admin.PostJSON(printBase+"/assignments", link).AssertRedirect(fmt.Sprintf("%s/matrix?code=%d", printBase, rows[1].CodeID))
	list["revision"], rate["unit"] = 4, "3"
	admin.PutJSON(path, list).AssertRedirect(printBase + "/lists")
	admin.AssertDatabaseHas("print_prices", db.Values{"combination_id": rows[1].ID, "unit_cents": 200})
	admin.AssertDatabaseHas("print_prices", db.Values{"combination_id": rows[0].ID, "unit_cents": 300})
	next := catalogID(t, admin, "print_tiers", "minimum", 10)
	admin.PutJSON(fmt.Sprintf("%s/tiers/%d", printBase, next), map[string]any{"active": true, "minimum": 11, "revision": 0}).AssertRedirect(printBase + "/tiers")
	list["revision"] = 5
	admin.PutJSON(path, list).AssertUnprocessable().AssertInvalid("tier_version")
}

func TestPrintListBatch(t *testing.T) {
	client := tests.NewAdmin(t)
	useRulesSocket(t, client)
	client = withRulesVersion(client)
	admin := client.ActingAs(new(client.Create(factories.User.State(factories.Admin))))
	code, err := db.Table("print_codes").InsertGetID(admin.Context(), db.Values{"code": "BATCH", "name": "Prova"})
	if err != nil {
		t.Fatal(err)
	}
	tier := catalogID(t, admin, "print_tiers", "minimum", 1)
	dest := fmt.Sprintf("%s/matrix?code=%d", printBase, code)
	pairs := []map[string]any{{"type_id": 1, "position_id": 1}, {"type_id": 1, "position_id": 2}}
	tierVersion := admin.Get(printBase + "/lists").Prop[string]("tierVersion")
	form := map[string]any{"tier_version": tierVersion, "currency": "EUR", "price_mode": "inclusive", "name": "Prova", "code": "batch", "code_id": code, "targets": pairs, "rates": []any{map[string]any{"tier_id": tier, "unit": "3"}}}
	admin.PostJSON(printBase+"/lists", form).AssertRedirect(dest)
	listID := catalogID(t, admin, "print_lists", "code", "BATCH")
	rows, err := db.Select[struct{ ID int64 }](admin.Context(), "SELECT id FROM print_combinations WHERE list_id=? ORDER BY id", listID)
	if err != nil || len(rows) != 2 {
		t.Fatal(err)
	}
	batch := map[string]any{"tier_version": tierVersion, "currency": "EUR", "price_mode": "inclusive", "action": "copy", "list_id": listID, "list_revision": 1, "code_id": code, "targets": append(pairs, map[string]any{"type_id": 1, "position_id": 3})}
	admin.PostJSON(printBase+"/assignments", batch).AssertRedirect(dest)
	admin.AssertDatabaseHas("print_combinations", db.Values{"code_id": code, "position_id": 3, "list_id": nil})
	targets := []map[string]any{{"id": rows[0].ID, "revision": 1}, {"id": rows[1].ID, "revision": 0}}
	batch["action"], batch["targets"] = "detach", targets
	admin.PostJSON(printBase+"/assignments", batch).AssertUnprocessable()
	admin.AssertDatabaseHas("print_combinations", db.Values{"id": rows[0].ID, "list_id": listID, "revision": 1})
	targets[1]["revision"] = 1
	admin.PostJSON(printBase+"/assignments", batch).AssertRedirect(dest)
	for _, row := range rows {
		admin.AssertDatabaseHas("print_combinations", db.Values{"id": row.ID, "list_id": nil, "revision": 2})
		admin.AssertDatabaseHas("print_prices", db.Values{"combination_id": row.ID, "unit_cents": 300})
	}

	admin.Get(printBase+"/lists").AssertProp("section", "lists")
	merge := map[string]any{"currency": "EUR", "price_mode": "inclusive", "code": "MERGED", "name": "Accorpato", "rows": targets}
	admin.PostJSON(printBase+"/merges", merge).AssertUnprocessable()
	for _, target := range targets {
		target["revision"] = 2
	}
	if _, err := db.Table("print_prices").WhereEq("combination_id", rows[0].ID).Update(admin.Context(), db.Values{"setup_cents": 55}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(printBase+"/merges", merge).AssertUnprocessable()
	if _, err := db.Table("print_prices").WhereEq("combination_id", rows[0].ID).Update(admin.Context(), db.Values{"setup_cents": 0}); err != nil {
		t.Fatal(err)
	}
	admin.PostJSON(printBase+"/merges", merge).AssertRedirect(printBase + "/lists")
	merged := catalogID(t, admin, "print_lists", "code", "MERGED")
	for _, row := range rows {
		admin.AssertDatabaseHas("print_combinations", db.Values{"id": row.ID, "list_id": merged})
	}
	third, err := db.Table("print_combinations").WhereEq("code_id", code).WhereEq("position_id", 3).Value[int64](admin.Context(), "id")
	if err != nil {
		t.Fatal(err)
	}
	merge["rows"] = []any{map[string]any{"id": third, "revision": 1}}
	merge["list"] = map[string]any{"id": merged, "revision": 1}
	admin.PostJSON(printBase+"/merges", merge).AssertRedirect(printBase + "/lists")
	admin.AssertDatabaseHas("print_combinations", db.Values{"id": third, "list_id": merged})
}
