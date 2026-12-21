package checkout

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/catalog"
)

var OrderStatuses = db.Table("shop_order_statuses")
var OrderStatusHistory = db.Table("shop_order_status_history")

const (
	StatusAwaiting  = "awaiting"
	StatusCustom    = "custom"
	StatusPreparing = "preparing"
	StatusShipped   = "shipped"
	StatusDelivered = "delivered"
	StatusCancelled = "cancelled"
	StatusRefunded  = "refunded"
)

type OrderStatus struct {
	ID        int64  `json:"id"`
	NameIT    string `json:"name_it" db:"name_it"`
	NameEN    string `json:"name_en" db:"name_en"`
	Color     string `json:"color"`
	Role      string `json:"role"`
	SortOrder int    `json:"sort_order"`
	Revision  int64  `json:"revision"`
}

type StatusHistoryEntry struct {
	AdminID   *int64    `json:"admin_id"`
	NameIT    string    `json:"name_it" db:"name_it"`
	NameEN    string    `json:"name_en" db:"name_en"`
	Color     string    `json:"color"`
	Revision  int64     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
}

type OrderView struct {
	Order
	Currency      string               `json:"currency"`
	DisplayStatus db.JSON[OrderStatus] `json:"display_status"`
}

func (view OrderView) CustomerReceipt() OrderView {
	if view.Status != "placed" || view.PaymentStatus != "pending" || view.GrossCents == 0 {
		view.Snapshot.V.Payment.Bank = nil
		view.Snapshot.V.Payment.Instructions = ""
		view.Snapshot.V.Payment.InstructionsEN = ""
	}
	return view
}

// CustomerOrders lists a customer's orders, newest first, without their snapshots.
func CustomerOrders(customerID int64) *db.Query {
	return WithStatus(Orders.WhereEq("customer_id", customerID).
		Select("id", "reference", "status", "payment_status", "fulfillment_status", "gross_cents", "created_at")).OrderByDesc("id")
}

const OrderCurrency = "coalesce(nullif(snapshot->>'currency', ''), 'EUR')"

func WithStatus(query *db.Query) *db.Query {
	return query.SelectRaw(`(SELECT to_jsonb(s) FROM shop_order_statuses AS s WHERE s.id=shop_orders.display_status_id) AS display_status`).
		SelectRaw(OrderCurrency + " AS currency")
}

func StatusChoices(ctx context.Context, onlyManual bool) ([]OrderStatus, error) {
	query := OrderStatuses
	if onlyManual {
		query = query.WhereRaw("lower(trim(name_it)) <> 'pagato' AND lower(trim(name_en)) <> 'paid'").WhereIn("role", []string{StatusAwaiting, StatusCustom, StatusPreparing})
	}
	return query.OrderBy("sort_order").OrderBy("id").Get[OrderStatus](ctx)
}

func (s OrderStatus) Manual() bool {
	return !PaymentLabel(s.NameIT, s.NameEN) && (s.Role == StatusAwaiting || s.Role == StatusCustom || s.Role == StatusPreparing)
}

func PaymentLabel(it, en string) bool {
	return strings.EqualFold(strings.TrimSpace(it), "pagato") || strings.EqualFold(strings.TrimSpace(en), "paid")
}

func (o Order) Unshipped() bool {
	return o.FulfillmentStatus == "pending" || o.FulfillmentStatus == StatusPreparing
}

func (order Order) checkRevisions(status, commercial *int64) error {
	if status == nil || *status != order.StatusRevision {
		return staleOrderStatus()
	}
	if commercial == nil || *commercial != order.CommercialRevision {
		return catalog.Invalid("commercial_revision", "L’ordine è cambiato. Ricarica la pagina e riprova.")
	}
	return nil
}

func SetOrderStatus(ctx context.Context, id, statusID int64, revision, commercial *int64, actor EventActor) error {
	return retryOrderWrite(ctx, func(ctx context.Context) error {
		order, err := Orders.LockForUpdate().Find[Order](ctx, id)
		if err != nil {
			return err
		}
		if err := order.checkRevisions(revision, commercial); err != nil {
			return err
		}
		target, err := OrderStatuses.SharedLock().Find[OrderStatus](ctx, statusID)
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.Invalid("status_id", "Seleziona uno stato disponibile.")
		}
		if err != nil {
			return err
		}
		if order.Status != "placed" || !order.Unshipped() || !target.Manual() {
			return catalog.Invalid("status_id", "Per questo stato usa l’operazione corrispondente sull’ordine.")
		}
		if target.Role == StatusAwaiting && order.PaymentStatus != "pending" {
			return catalog.Invalid("status_id", "Il pagamento è già registrato.")
		}
		if order.DisplayStatusID == target.ID {
			return nil
		}
		values := db.Values{}
		preparing := target.Role == StatusPreparing && order.FulfillmentStatus == "pending"
		if preparing {
			if order.PaymentStatus == StatusRefunded {
				return catalog.Invalid("status_id", "L’ordine non può essere messo in preparazione.")
			}
			values["fulfillment_status"] = StatusPreparing
		}
		if err := writeOrderTransition(ctx, order, values, &target, &actor.ID); err != nil {
			return err
		}
		if preparing {
			return recordOrderEvent(ctx, order, actor, RecordPreparation, "", 0, "")
		}
		return nil
	})
}

func statusForRole(ctx context.Context, role string) (OrderStatus, error) {
	return OrderStatuses.WhereEq("role", role).SharedLock().First[OrderStatus](ctx)
}

func insertOrder(ctx context.Context, values db.Values, payment Option, adminID *int64) (int64, error) {
	var target OrderStatus
	var err error
	if payment.InitialStatusID == nil {
		target, err = statusForRole(ctx, StatusAwaiting)
	} else {
		target, err = OrderStatuses.SharedLock().Find[OrderStatus](ctx, *payment.InitialStatusID)
	}
	if err != nil {
		return 0, err
	}
	if !target.Manual() {
		return 0, catalog.Invalid("review", "Lo stato iniziale del metodo di pagamento non è disponibile.")
	}
	values["display_status_id"] = target.ID
	if target.Role == StatusPreparing {
		values["fulfillment_status"] = StatusPreparing
	}
	id, err := Orders.InsertGetID(ctx, values)
	if err != nil {
		return 0, err
	}
	return id, recordOrderStatus(ctx, id, 0, target, adminID)
}

func writeOrderTransition(ctx context.Context, order Order, fields db.Values, target *OrderStatus, adminID *int64) error {
	changed := target != nil && target.ID != order.DisplayStatusID
	if changed {
		fields["display_status_id"], fields["status_revision"] = target.ID, order.StatusRevision+1
	}
	if _, err := Orders.WhereEq("id", order.ID).Update(ctx, fields); err != nil {
		return err
	}
	if !changed {
		return nil
	}
	return recordOrderStatus(ctx, order.ID, order.StatusRevision+1, *target, adminID)
}

func recordOrderStatus(ctx context.Context, orderID, revision int64, status OrderStatus, adminID *int64) error {
	return OrderStatusHistory.Insert(ctx, db.Values{"order_id": orderID, "status_id": status.ID, "admin_id": adminID, "revision": revision,
		"name_it": status.NameIT, "name_en": status.NameEN, "color": status.Color, "created_at": date.Now(ctx)})
}

func staleOrderStatus() error {
	return catalog.Invalid("status_revision", "Lo stato dell’ordine è cambiato. Ricarica la pagina e riprova.")
}

func ValidStatusColor(color string) bool {
	return len(color) == 7 && color[0] == '#' && !strings.ContainsFunc(color[1:], func(c rune) bool {
		return (c < '0' || c > '9') && (c < 'a' || c > 'f')
	})
}
