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
	list := map[string]any{"currency": "EUR", "price_mode": "inclusive", "name": "Standard", "code": "ser", "rates": []any{rate}, "guaranteed_quantity": 3, "guaranteed": "12"}
	admin.PostJSON(printBase+"/lists", list).AssertRedirect(printBase + "/lists")
	id := catalogID(t, admin, "print_lists", "code", "SER")
	path := fmt.Sprintf("%s/lists/%d", printBase, id)
	admin.PostJSON(printBase+"/lists", list).AssertUnprocessable()
	admin.Get(printBase+"/lists").AssertProp("lists.0.prices.0.unit_cents", 125)
	rows, err := db.Select[struct{ ID, CodeID int64 }](admin.Context(), "SELECT DISTINCT ON (code_id) id,code_id FROM print_combinations ORDER BY code_id,id LIMIT 2")
	if err != nil || len(rows) != 2 {
		t.Fatal(err)
	}
	link := map[string]any{"currency": "EUR", "price_mode": "inclusive", "list_id": id, "action": "link"}
	for i, row := range rows {
		link["code_id"], link["id"], link["list_revision"] = row.CodeID, row.ID, i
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
}
