package customizations

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	p "app/internal/configprotocol"
	"app/services"
	"app/support/catalog"
)

type combination struct {
	ListID             *int64 `json:"list_id"`
	ID                 int64  `json:"id"`
	CodeID             int64  `json:"code_id"`
	TypeID             int64  `json:"type_id"`
	PositionID         int64  `json:"position_id"`
	Technique          string `json:"technique"`
	Position           string `json:"position"`
	GuaranteedQuantity int    `json:"guaranteed_quantity"`
	GuaranteedCents    int64  `json:"guaranteed_cents"`
	Active             bool   `json:"active"`
	Revision           int64  `json:"revision"`
}
type price = p.Price

func combinations(ctx context.Context, code int64) ([]combination, error) {
	return db.Table("print_combinations AS b").Join("print_types AS t", "t.id", "=", "b.type_id").
		Join("print_positions AS p", "p.id", "=", "b.position_id").WhereEq("b.code_id", code).
		Select("b.*", "p.name AS position", "t.name AS technique").OrderBy("p.sort_order").OrderBy("p.id").OrderBy("t.sort_order").OrderBy("t.id").Get[combination](ctx)
}

func StoreCombination(r *web.Request) *web.Response { return saveCombination(r, 0) }

func UpdateCombination(r *web.Request) *web.Response {
	id, err := strconv.ParseInt(r.PathValue("combination"), 10, 64)
	if err != nil || id < 1 {
		return web.Abort(404)
	}
	return saveCombination(r, id)
}

func saveCombination(r *web.Request, id int64) *web.Response {
	f, err := r.Bind[struct {
		p.MatrixInput
		PriceGuard
	}]()
	if err != nil {
		return web.Fail(err)
	}
	decision, err := services.From(r).Configurator.Active().Evaluate(r, p.Request{Operation: "matrix", Matrix: &f.MatrixInput})
	if err != nil {
		return web.Abort(503)
	}
	if issue := decision.Issue; issue != nil {
		return web.Invalid(issue.Field, issue.Message)
	}
	guaranteed, prices := decision.Guaranteed, decision.Prices
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := lockPrices(ctx, f.Currency, f.PriceMode); err != nil {
			return err
		}
		return f.protect(ctx, func() error {
			values := db.Values{"template_prices": false, "guaranteed_quantity": f.GuaranteedQuantity, "guaranteed_cents": guaranteed, "active": f.Active}
			if id == 0 {
				values["code_id"], values["type_id"], values["position_id"] = f.CodeID, f.TypeID, f.PositionID
				id, err = db.Table("print_combinations").InsertGetID(ctx, values)
			} else {
				values["revision"] = f.Revision + 1
				var n int64
				n, err = db.Table("print_combinations").WhereEq("id", id).WhereEq("code_id", f.CodeID).WhereEq("type_id", f.TypeID).WhereEq("position_id", f.PositionID).WhereEq("revision", f.Revision).WhereNull("list_id").Update(ctx, values)
				if err == nil && n == 0 {
					return catalog.Invalid("revision", lang.Get(ctx, stale))
				}
			}
			if err != nil {
				return err
			}
			if _, err = db.Table("print_prices").WhereEq("combination_id", id).Delete(ctx); err != nil {
				return err
			}
			for _, p := range prices {
				if err = db.Table("print_prices").Insert(ctx, db.Values{"combination_id": id, "tier_id": p.TierID, "unit_cents": p.UnitCents, "setup_cents": p.SetupCents}); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if db.IsUniqueViolation(err) {
		return web.Invalid("combination", lang.Get(r, "This combination already exists in the print code."))
	}
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("combination", lang.Get(r, "Select a code, a technique, a position and existing scallions."))
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(fmt.Sprintf("%s/matrix?code=%d", base, f.CodeID))
}

type codeLink struct {
	ID         int64 `json:"id"`
	CodeID     int64 `json:"code_id"`
	PositionID int64 `json:"position_id"`
	TypeID     int64 `json:"type_id"`
	Revision   int64 `json:"revision"`
	Active     bool  `json:"active"`
}

type codeLinkChange struct {
	ID         int64  `json:"id"`
	PositionID int64  `json:"position_id"`
	TypeID     int64  `json:"type_id"`
	Revision   *int64 `json:"revision"`
	Active     *bool  `json:"active"`
}

// Only change availability. Prices and product exclusions belong to the existing combination.
func updateCodeLinks(ctx context.Context, code int64, changes []codeLinkChange) error {
	seen := map[[2]int64]bool{}
	for _, link := range changes {
		key := [2]int64{link.PositionID, link.TypeID}
		if seen[key] || link.PositionID <= 0 || link.TypeID <= 0 || link.Active == nil || link.ID < 0 {
			return catalog.Invalid("changes", lang.Get(ctx, "Not valid or duplicated matching."))
		}
		seen[key] = true
		table := db.Table("print_combinations")
		if link.ID == 0 {
			if !*link.Active || link.Revision != nil {
				return catalog.Invalid("changes", lang.Get(ctx, "New match is not valid."))
			}
			err := table.Insert(ctx, db.Values{"code_id": code, "position_id": link.PositionID, "type_id": link.TypeID, "active": true})
			if db.IsUniqueViolation(err) {
				return catalog.Invalid("changes", lang.Get(ctx, stale))
			}
			if err != nil {
				return err
			}
			continue
		}
		if link.Revision == nil || *link.Revision < 0 {
			return catalog.Invalid("changes", lang.Get(ctx, stale))
		}
		n, err := table.WhereEq("code_id", code).WhereEq("id", link.ID).
			WhereEq("position_id", link.PositionID).WhereEq("type_id", link.TypeID).
			WhereEq("revision", *link.Revision).Update(ctx, db.Values{"active": *link.Active, "revision": *link.Revision + 1})
		if err != nil {
			return err
		}
		if n == 0 {
			return catalog.Invalid("changes", lang.Get(ctx, stale))
		}
	}
	return nil
}
