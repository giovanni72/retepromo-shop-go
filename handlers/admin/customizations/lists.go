package customizations

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	p "app/internal/configprotocol"
	"app/services"
	"app/support/catalog"
	"app/support/fiscal"
)

func listProps(ctx context.Context, props inertia.Props) error {
	rows, err := db.Select[struct{ Data db.JSON[map[string]any] }](ctx, `
 SELECT (to_jsonb(l)-'localized_text') || jsonb_build_object(
 'prices',coalesce((SELECT jsonb_agg(r ORDER BY tier_id) FROM print_list_prices r WHERE list_id=l.id),'[]'),
 'links',coalesce((SELECT jsonb_agg(jsonb_build_object('id',b.id,'label',concat_ws(' · ',c.code,t.name,s.name)) ORDER BY c.code,t.name,s.name)
 FROM print_combinations b JOIN print_types t ON t.id=b.type_id JOIN print_positions s ON s.id=b.position_id JOIN print_codes c ON c.id=b.code_id WHERE b.list_id=l.id),'[]')
 ) AS data FROM print_lists l ORDER BY l.code`)
	if err != nil {
		return err
	}
	lists := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		lists = append(lists, row.Data.V)
	}
	props["lists"] = lists
	return nil
}

func StoreList(r *web.Request) *web.Response { return saveList(r, 0) }
func UpdateList(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("list"), 10, 64)
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return saveList(r, id)
}

func saveList(r *web.Request, id int64) *web.Response {
	f, err := r.Bind[struct {
		p.MatrixInput
		PriceGuard
		Code    string       `json:"code"`
		Name    string       `json:"name"`
		Targets []listTarget `json:"targets"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if id != 0 && len(f.Targets) > 0 {
		return web.Invalid("targets", lang.Get(r, stale))
	}
	f.Code = strings.ToUpper(strings.TrimSpace(f.Code))
	f.Name = strings.TrimSpace(f.Name)
	if f.Code == "" || f.Name == "" || utf8.RuneCountInString(f.Code) > 64 || utf8.RuneCountInString(f.Name) > 120 {
		return web.Invalid("code", lang.Get(r, "Enter code (max 64 characters) and description (max 120 characters)."))
	}
	decision, err := services.From(r).Configurator.Active().Evaluate(r, p.Request{Operation: "matrix", Matrix: &f.MatrixInput})
	if err != nil {
		return web.Abort(503)
	}
	if issue := decision.Issue; issue != nil {
		return web.Invalid(issue.Field, issue.Message)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := lockPrices(ctx, f.Currency, f.PriceMode); err != nil {
			return err
		}
		return f.protect(ctx, func() error {
			values := db.Values{"code": f.Code, "name": f.Name, "guaranteed_quantity": f.GuaranteedQuantity, "guaranteed_cents": decision.Guaranteed}
			if id == 0 {
				newID, err := db.Table("print_lists").InsertGetID(ctx, values)
				if err != nil {
					return err
				}
				id = newID
			} else {
				values["revision"] = f.Revision + 1
				n, err := db.Table("print_lists").WhereEq("id", id).WhereEq("revision", f.Revision).Update(ctx, values)
				if err != nil {
					return err
				}
				if n != 1 {
					return catalog.Invalid("revision", lang.Get(ctx, stale))
				}
				if _, err = db.Table("print_list_prices").WhereEq("list_id", id).Delete(ctx); err != nil {
					return err
				}
			}
			for _, rate := range decision.Prices {
				if err := db.Table("print_list_prices").Insert(ctx, db.Values{"list_id": id, "tier_id": rate.TierID, "unit_cents": rate.UnitCents, "setup_cents": rate.SetupCents}); err != nil {
					return err
				}
			}
			if len(f.Targets) > 0 {
				return (listAssignment{Action: "link", ListID: id, CodeID: f.CodeID, Targets: f.Targets}).applyAll(ctx)
			}
			// Keep the existing quote and cart snapshots consistent in the same transaction.
			if _, err := db.Exec(ctx, `UPDATE print_combinations SET revision=revision+1, guaranteed_quantity=?, guaranteed_cents=? WHERE list_id=?`, f.GuaranteedQuantity, decision.Guaranteed, id); err != nil {
				return err
			}
			if _, err := db.Exec(ctx, `DELETE FROM print_prices USING print_combinations b WHERE combination_id=b.id AND b.list_id=?`, id); err != nil {
				return err
			}
			_, err := db.Exec(ctx, `INSERT INTO print_prices SELECT b.id,r.tier_id,r.unit_cents,r.setup_cents FROM print_combinations b JOIN print_list_prices r ON r.list_id=b.list_id WHERE b.list_id=?`, id)
			return err
		})
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("code", lang.Get(r, "List code already used."))
	}
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("rates", lang.Get(r, stale))
	}
	if err != nil {
		return web.Fail(err)
	}
	if len(f.Targets) > 0 {
		return web.Redirect(fmt.Sprintf("%s/matrix?code=%d", base, f.CodeID))
	}
	return web.Redirect(base + "/lists")
}

func lockPrices(ctx context.Context, currency, mode string) error {
	settings, err := fiscal.Lock(ctx)
	if err != nil {
		return err
	}
	if settings.Currency != currency || settings.PriceMode != mode {
		return catalog.Invalid("currency", lang.Get(ctx, "Currency or changed VAT mode. Reload the price list."))
	}
	return nil
}

type listTarget struct {
	ID         int64 `json:"id"`
	Revision   int64 `json:"revision"`
	TypeID     int64 `json:"type_id"`
	PositionID int64 `json:"position_id"`
}
type listAssignment struct {
	PriceGuard
	Targets      []listTarget `json:"targets"`
	CodeID       int64        `json:"code_id"`
	Currency     string       `json:"currency"`
	PriceMode    string       `json:"price_mode"`
	Action       string       `json:"action"`
	ListID       int64        `json:"list_id"`
	ListRevision int64        `json:"list_revision"`
	ID           int64        `json:"id"`
	Revision     int64        `json:"revision"`
}

func Assign(r *web.Request) *web.Response {
	f, err := r.Bind[listAssignment]()
	if err != nil {
		return web.Fail(err)
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := lockPrices(ctx, f.Currency, f.PriceMode); err != nil {
			return err
		}
		if f.ID > 0 {
			if len(f.Targets) > 0 {
				return catalog.Invalid("targets", lang.Get(ctx, stale))
			}
			f.Targets = []listTarget{{ID: f.ID, Revision: f.Revision}}
		}
		if f.Action == "detach" {
			return f.applyAll(ctx)
		}
		return f.protect(ctx, func() error { return f.applyAll(ctx) })
	})
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("targets", lang.Get(r, stale))
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(fmt.Sprintf("%s/matrix?code=%d", base, f.CodeID))
}

func (f listAssignment) applyAll(ctx context.Context) error {
	if len(f.Targets) < 1 || len(f.Targets) > 500 || f.CodeID <= 0 {
		return catalog.Invalid("targets", lang.Get(ctx, "Select from 1 to 500 combinations."))
	}
	seen := map[int64]bool{}
	changed := map[int64]bool{}
	for _, target := range f.Targets {
		f.ID, f.Revision = target.ID, target.Revision
		if f.ID == 0 {
			if target.TypeID <= 0 || target.PositionID <= 0 || f.Revision != 0 || f.Action == "detach" {
				return catalog.Invalid("targets", lang.Get(ctx, stale))
			}
			inserted, err := db.Select[struct{ ID int64 }](ctx, `INSERT INTO print_combinations(code_id,type_id,position_id)
 VALUES(?,?,?) ON CONFLICT(code_id,type_id,position_id) DO NOTHING RETURNING id`, f.CodeID, target.TypeID, target.PositionID)
			if err != nil {
				return err
			}
			if len(inserted) == 0 {
				continue
			}
			f.ID = inserted[0].ID
		} else if target.TypeID != 0 || target.PositionID != 0 || seen[f.ID] {
			return catalog.Invalid("targets", lang.Get(ctx, stale))
		}
		seen[f.ID] = true
		if err := f.apply(ctx, changed); err != nil {
			return err
		}

	}
	for id := range changed {
		if id > 0 {
			if _, err := db.Exec(ctx, "UPDATE print_lists SET revision=revision+1 WHERE id=?", id); err != nil {
				return err
			}
		}
	}
	if len(seen) == 0 {
		return catalog.Invalid("targets", lang.Get(ctx, "The combinations already exist. Reload the matrix."))
	}
	return nil
}

func (f listAssignment) apply(ctx context.Context, changed map[int64]bool) error {
	rows, err := db.Select[struct{ ListID int64 }](ctx, "SELECT coalesce(list_id,0) AS list_id FROM print_combinations WHERE id=? AND code_id=? AND revision=? FOR UPDATE", f.ID, f.CodeID, f.Revision)
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return catalog.Invalid("revision", lang.Get(ctx, stale))
	}
	old := rows[0].ListID
	if f.Action == "detach" && old == 0 {
		return catalog.Invalid("list_id", lang.Get(ctx, "Work already independent."))
	}
	values := db.Values{"revision": f.Revision + 1, "list_id": nil}
	switch f.Action {
	case "link", "copy":
		lists, err := db.Select[struct {
			GuaranteedQuantity int
			GuaranteedCents    int64
		}](ctx, "SELECT guaranteed_quantity, guaranteed_cents FROM print_lists WHERE id=? AND revision=?", f.ListID, f.ListRevision)
		if err != nil {
			return err
		}
		if len(lists) != 1 {
			return catalog.Invalid("list_id", lang.Get(ctx, stale))
		}
		if f.Action == "link" {
			values["list_id"] = f.ListID
			changed[f.ListID] = true
		}
		values["template_prices"] = false
		values["guaranteed_quantity"], values["guaranteed_cents"] = lists[0].GuaranteedQuantity, lists[0].GuaranteedCents
		if _, err = db.Table("print_prices").WhereEq("combination_id", f.ID).Delete(ctx); err != nil {
			return err
		}
		if _, err = db.Exec(ctx, `INSERT INTO print_prices SELECT ?,tier_id,unit_cents,setup_cents FROM print_list_prices WHERE list_id=?`, f.ID, f.ListID); err != nil {
			return err
		}
	case "detach":
	default:
		return catalog.Invalid("action", lang.Get(ctx, "Operation not valid."))
	}
	if _, err = db.Table("print_combinations").WhereEq("id", f.ID).Update(ctx, values); err != nil {
		return err
	}
	// A confirmation must cover exactly the links shown to the editor.
	changed[old] = true
	return nil
}
