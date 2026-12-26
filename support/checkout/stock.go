package checkout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/support/cart"
	"app/support/catalog"
	"app/support/operationlog"
)

var StockMovements = db.Table("shop_order_stock_movements")

const (
	stockConfirmed = "confirmation"
	stockRevised   = "revision"
	stockCancelled = "cancellation"
	stockRefunded  = "refund"
	stockExpired   = "expiry"
)

type StockMovement struct {
	ReturnEventID *int64 `json:"return_event_id,omitempty"`
	cart.ItemKey
	ID         int64     `json:"id"`
	Revision   int64     `json:"revision"`
	Code       string    `json:"code"`
	Kind       string    `json:"kind"`
	Source     string    `json:"source"`
	Quantity   int       `json:"quantity"`
	StockAfter *int      `json:"stock_after"`
	CreatedAt  time.Time `json:"created_at"`
}

func orderStockDebits(ctx context.Context, order Order, saveMissing bool) ([]StockMovement, error) {
	if order.ID == 0 {
		return nil, nil
	}
	debits, err := StockMovements.WhereEq("order_id", order.ID).WhereEq("revision", order.CommercialRevision).
		WhereEq("kind", "debit").OrderBy("product_id").OrderBy("variant_id").Get[StockMovement](ctx)
	if err != nil || len(debits) != 0 || order.Status != "placed" {
		return debits, err
	}
	// Orders written by the previous binary during an upgrade can lack a recorded debit.
	for _, line := range order.Snapshot.V.Lines {
		if line.StockManaged {
			debits = append(debits, StockMovement{
				ItemKey: line.Key(), Revision: order.CommercialRevision, Code: line.Code,
				Kind: "debit", Source: "legacy", Quantity: line.Quantity, CreatedAt: order.CreatedAt,
			})
		}
	}
	slices.SortFunc(debits, func(a, b StockMovement) int {
		return compareMerchandise(a.ItemKey, b.ItemKey)
	})
	if saveMissing {
		err = writeStockMovements(ctx, order.ID, debits)
	}
	return debits, err
}

func applyOrderStock(ctx context.Context, previous []StockMovement, current []cart.Line, revision int64, source string) ([]StockChange, []StockMovement, error) {
	deltas := map[cart.ItemKey]int{}
	movements := make([]StockMovement, 0, len(previous)+len(current))
	for _, debit := range previous {
		deltas[debit.ItemKey] += debit.Quantity
		debit.Kind, debit.Source = "credit", source
		movements = append(movements, debit)
	}
	debitIndex := map[cart.ItemKey]int{}
	for _, line := range current {
		if !line.StockManaged {
			continue
		}
		key := line.Key()
		deltas[key] -= line.Quantity
		if index, exists := debitIndex[key]; exists {
			movements[index].Quantity += line.Quantity
			continue
		}
		debitIndex[key] = len(movements)
		movements = append(movements, StockMovement{
			ItemKey: key, Revision: revision, Code: line.Code, Kind: "debit", Source: source, Quantity: line.Quantity,
		})
	}
	changes := []StockChange{}
	balances := make(map[cart.ItemKey]int, len(deltas))
	for _, key := range slices.SortedFunc(maps.Keys(deltas), compareMerchandise) {
		delta := deltas[key]
		stock, err := updateStock(ctx, key, delta)
		if err != nil {
			return nil, nil, err
		}
		balances[key] = stock
		if delta != 0 {
			changes = append(changes, StockChange{key, delta})
		}
	}
	// A revision replaces the reservation atomically. Both entries share the committed balance.
	for i := range movements {
		movements[i].StockAfter = new(balances[movements[i].ItemKey])
	}
	return changes, movements, nil
}

func restoreStock(ctx context.Context, order Order, source string) ([]string, error) {
	debits, err := orderStockDebits(ctx, order, true)
	if err != nil {
		return nil, err
	}
	var lastProduct int64
	for _, debit := range debits {
		if debit.ProductID == lastProduct {
			continue
		}
		if _, err := catalog.ProductForUpdate(ctx, debit.ProductID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		lastProduct = debit.ProductID
	}
	var skipped []string
	credits := make([]StockMovement, 0, len(debits))
	for _, debit := range debits {
		stock, err := updateStock(ctx, debit.ItemKey, debit.Quantity)
		if errors.Is(err, sql.ErrNoRows) {
			exists, err := stockItem(debit.ItemKey).Exists(ctx)
			if err != nil {
				return nil, err
			}
			if exists {
				return nil, catalog.Invalid("action", fmt.Sprintf(lang.Get(ctx, "Stock would exceed the catalogue limit. Check item %s."), debit.Code))
			}
			skipped = append(skipped, debit.Code)
			continue
		}
		if err != nil {
			return nil, err
		}
		debit.Kind, debit.Source, debit.StockAfter = "credit", source, &stock
		credits = append(credits, debit)
	}
	return skipped, writeStockMovements(ctx, order.ID, credits)
}

func writeStockMovements(ctx context.Context, orderID int64, movements []StockMovement) error {
	if len(movements) == 0 {
		return nil
	}
	if !db.From(ctx).InTransaction() {
		return errors.New("stock movements require an order transaction")
	}
	operationlog.Observe(ctx, "stock.movements", orderID)
	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(movements))
	for _, movement := range movements {
		createdAt := now
		if movement.Source == "legacy" {
			createdAt = movement.CreatedAt
		}
		rows = append(rows, db.Values{
			"order_id": orderID, "revision": movement.Revision, "product_id": movement.ProductID, "variant_id": movement.VariantID,
			"code": movement.Code, "kind": movement.Kind, "source": movement.Source, "quantity": movement.Quantity,
			"return_event_id": movement.ReturnEventID, "stock_after": movement.StockAfter, "created_at": createdAt,
		})
	}
	return StockMovements.Insert(ctx, rows...)
}

func stockItem(key cart.ItemKey) *db.Query {
	if key.VariantID != 0 {
		return db.Table("catalog_variants").WhereEq("id", key.VariantID).WhereEq("product_id", key.ProductID)
	}
	return db.Table("catalog_products").WhereEq("id", key.ProductID)
}

func updateStock(ctx context.Context, key cart.ItemKey, delta int) (int, error) {
	query := stockItem(key)
	if delta == 0 {
		return query.Value[int](ctx, "stock")
	}
	if !db.From(ctx).InTransaction() {
		return 0, errors.New("stock changes require an order transaction")
	}
	return query.Where("stock", ">=", max(0, -delta)).Where("stock", "<=", catalog.MaxQuantity-max(0, delta)).
		Select("stock").UpdateReturning[int](ctx, db.Values{
		"stock": db.Raw("stock + ?", delta), "stock_revision": db.Raw("stock_revision + 1"),
		"revision": db.Raw("revision + 1"), "updated_at": date.Now(ctx),
	})
}
