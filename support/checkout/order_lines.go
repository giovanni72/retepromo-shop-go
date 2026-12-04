package checkout

import (
	"context"

	"go.laravel.com/db"
)

type StockMovementWithLine struct {
	StockMovement
	LineID *int64 `json:"line_id,omitempty"`
}

func OrderLineIDs(ctx context.Context, orderID, revision int64) ([]int64, error) {
	return db.Table("shop_order_lines").WhereEq("order_id", orderID).WhereEq("revision", revision).
		OrderBy("position").Pluck[int64](ctx, "id")
}

func StockMovementsWithOrderLines(orderID int64) *db.Query {
	return StockMovements.WhereEq("order_id", orderID).Select("shop_order_stock_movements.*").SelectRaw(`(
		SELECT min(l.id) FROM shop_order_lines l
		WHERE l.order_id = shop_order_stock_movements.order_id
			AND l.revision = shop_order_stock_movements.revision
			AND l.details->>'product_id' = shop_order_stock_movements.product_id::text
			AND COALESCE(l.details->>'variant_id', '0') = shop_order_stock_movements.variant_id::text
		HAVING count(*) = 1
	) AS line_id`)
}
