package customizations

import (
	"context"
	"fmt"
	"strconv"

	"app/support/catalog"
	"app/support/fiscal"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

type combination struct {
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
type price struct {
	CombinationID int64 `json:"combination_id"`
	TierID        int64 `json:"tier_id"`
	UnitCents     int64 `json:"unit_cents"`
	SetupCents    int64 `json:"setup_cents"`
}

func combinations(ctx context.Context, code int64) ([]combination, error) {
	return db.Table("print_combinations AS b").Join("print_types AS t", "t.id", "=", "b.type_id").
		Join("print_positions AS p", "p.id", "=", "b.position_id").WhereEq("b.code_id", code).
		Select("b.*", "p.name AS position", "t.name AS technique").OrderBy("p.sort_order").OrderBy("p.id").OrderBy("t.sort_order").OrderBy("t.id").Get[combination](ctx)
}

type rateInput struct {
	TierID int64  `json:"tier_id"`
	Unit   string `json:"unit"`
	Setup  string `json:"setup"`
}
type matrixInput struct {
	Revision           int64        `json:"revision"`
	CodeID             int64        `json:"code_id"`
	PositionID         int64        `json:"position_id"`
	TypeID             int64        `json:"type_id"`
	Active             bool         `json:"active"`
	Currency           string       `json:"currency"`
	PriceMode          string       `json:"price_mode"`
	GuaranteedQuantity int          `json:"guaranteed_quantity"`
	Guaranteed         string       `json:"guaranteed"`
	Rates              *[]rateInput `json:"rates"`
}

func money(input string) (int64, bool) {
	if input == "" {
		return 0, true
	}
	cents, ok := catalog.PriceCents(input)
	return cents, ok && cents <= 99999999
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
	f, err := r.Bind[matrixInput]()
	if err != nil {
		return web.Fail(err)
	}
	guaranteed, ok := money(f.Guaranteed)
	if !ok || f.GuaranteedQuantity < 0 || f.GuaranteedQuantity > catalog.MaxQuantity || (guaranteed == 0) != (f.GuaranteedQuantity == 0) {
		return web.Invalid("guaranteed", "Per il minimo garantito indica sia quantità sia importo, oppure lascia entrambi a zero.")
	}
	if f.Rates == nil {
		return web.Invalid("rates", "Invia i prezzi per scaglione.")
	}
	prices := make([]price, 0, len(*f.Rates))
	seen := map[int64]bool{}
	for _, row := range *f.Rates {
		cents, ok := money(row.Unit)
		setup, setupOK := money(row.Setup)
		if row.TierID <= 0 || seen[row.TierID] || !ok || !setupOK || (cents == 0 && (setup != 0 || row.Unit != "")) {
			return web.Invalid("rates", "Usa scaglioni distinti e prezzi positivi con massimo due decimali. Lascia vuoti i prezzi da completare.")
		}
		seen[row.TierID] = true
		if cents > 0 {
			prices = append(prices, price{TierID: row.TierID, UnitCents: cents, SetupCents: setup})
		}
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		settings, err := fiscal.Lock(ctx)
		if err != nil {
			return err
		}
		if settings.Currency != f.Currency || settings.PriceMode != f.PriceMode {
			return catalog.Invalid("currency", "Valuta o modalità IVA cambiata. Ricarica il listino.")
		}
		values := db.Values{"template_prices": false, "guaranteed_quantity": f.GuaranteedQuantity, "guaranteed_cents": guaranteed, "active": f.Active}
		if id == 0 {
			values["code_id"], values["type_id"], values["position_id"] = f.CodeID, f.TypeID, f.PositionID
			id, err = db.Table("print_combinations").InsertGetID(ctx, values)
		} else {
			values["revision"] = f.Revision + 1
			var n int64
			n, err = db.Table("print_combinations").WhereEq("id", id).WhereEq("code_id", f.CodeID).WhereEq("type_id", f.TypeID).WhereEq("position_id", f.PositionID).WhereEq("revision", f.Revision).Update(ctx, values)
			if err == nil && n == 0 {
				return catalog.Invalid("revision", stale)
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
	if db.IsUniqueViolation(err) {
		return web.Invalid("combination", "Questo abbinamento esiste già nel codice stampa.")
	}
	if db.FailureOf(err) == db.ForeignKeyViolation {
		return web.Invalid("combination", "Seleziona un codice, una tecnica, una posizione e scaglioni esistenti.")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(fmt.Sprintf("%s?code=%d", base, f.CodeID))
}
