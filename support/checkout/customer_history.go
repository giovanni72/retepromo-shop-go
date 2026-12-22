package checkout

import (
	"app/support/shoplocale"
	"context"
	"time"
)

type CustomerEvent struct {
	At         time.Time `json:"at"`
	Italian    string    `json:"it"`
	English    string    `json:"en"`
	Production bool      `json:"production,omitempty"`
}

func CustomerHistory(ctx context.Context, o OrderView) ([]CustomerEvent, error) {
	type transition struct {
		CreatedAt  time.Time
		NameIT     string `db:"name_it"`
		NameEN     string `db:"name_en"`
		Role       string
		Production bool
	}
	statuses, err := OrderStatusHistory.Join("shop_order_statuses AS s", "s.id", "=", "shop_order_status_history.status_id").
		WhereEq("order_id", o.ID).WhereEq("s.hidden", false).
		Select("shop_order_status_history.created_at", "shop_order_status_history.name_en", "s.role", "s.production").SelectRaw(shoplocale.Column("s", "name", "shop_order_status_history.name_it", shoplocale.Current(ctx)) + " AS name_it").
		OrderByDesc("shop_order_status_history.revision").Get[transition](ctx)
	if err != nil {
		return nil, err
	}
	result := []CustomerEvent{}
	for _, s := range statuses {
		if o.PickupOrder {
			switch s.Role {
			case StatusShipped:
				s.NameIT, s.NameEN = "Ritiro in sede", "Collection"
			case StatusDelivered:
				s.NameIT, s.NameEN = "Ritirato", "Collected"
			}
		}
		result = append(result, CustomerEvent{s.CreatedAt, s.NameIT, s.NameEN, s.Production})
	}
	if o.PaidAt != nil {
		result = append(result, CustomerEvent{*o.PaidAt, "Pagamento ricevuto", "Payment received", false})
	}
	return append(result, CustomerEvent{o.CreatedAt, "Ordine ricevuto", "Order received", false}), nil
}
