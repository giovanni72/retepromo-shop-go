package checkout

import (
	"context"

	"go.laravel.com/db"
)

const (
	PaymentWork  = "payment"
	ShipmentWork = "shipment"

	awaitingPayment  = "status = 'placed' AND payment_status = 'pending' AND gross_cents > 0"
	awaitingShipment = "status = 'placed' AND fulfillment_status IN ('pending', 'preparing')"
)

type OrderCounts struct {
	Total    int64 `json:"total"`
	Payment  int64 `json:"payment"`
	Shipment int64 `json:"shipment"`
}

func CountOrders(ctx context.Context) (OrderCounts, error) {
	return Orders.SelectRaw("count(*) AS total").
		SelectRaw("count(*) FILTER (WHERE " + awaitingPayment + ") AS payment").
		SelectRaw("count(*) FILTER (WHERE " + awaitingShipment + ") AS shipment").
		First[OrderCounts](ctx)
}

func WorkOrders(query *db.Query, queue string) *db.Query {
	switch queue {
	case PaymentWork:
		return query.WhereRaw(awaitingPayment)
	case ShipmentWork:
		return query.WhereRaw(awaitingShipment)
	default:
		return query
	}
}
