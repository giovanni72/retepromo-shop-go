package checkout

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/mails"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
)

var Events = db.Table("shop_order_events")

const (
	RecordPreparation = "preparation"
	RecordPayment     = "payment"
	RecordShipment    = "shipment"
	RecordDelivery    = "delivery"
	CancelOrder       = "cancel"
	UpdateTracking    = "tracking"
	RecordNote        = "note"
)

type Event struct {
	ID                int64                         `json:"id"`
	AdminID           *int64                        `json:"admin_id"`
	AdministratorID   *int64                        `json:"administrator_id,omitempty"`
	AdministratorName string                        `json:"administrator_name"`
	Action            string                        `json:"action"`
	Note              string                        `json:"note"`
	Tracking          *db.JSON[FulfillmentTracking] `db:"fulfillment_tracking" json:"tracking,omitempty"`
	CreatedAt         time.Time                     `json:"created_at"`
}

type EventActor struct {
	ID   int64
	Name string
}

type FulfillmentTracking struct {
	Carrier string `json:"carrier"`
	Code    string `json:"code"`
	URL     string `json:"url"`
}

type TrackingDetails struct {
	Code     string `json:"tracking"`
	Carrier  string `json:"tracking_carrier"`
	URL      string `json:"tracking_url"`
	Revision *int64 `json:"tracking_revision"`
}

type OrderOperation struct {
	Override bool   `json:"override"`
	Action   string `json:"action"`
	TrackingDetails
	Reason             string `json:"reason"`
	CommercialRevision *int64 `json:"commercial_revision"`
	StatusRevision     *int64 `json:"status_revision"`
	RequestKey         string `json:"request_key" transform:"lowercase"`
}

func (operation OrderOperation) Fulfillment() bool {
	switch operation.Action {
	case RecordPreparation, RecordShipment, RecordDelivery, UpdateTracking:
		return true
	default:
		return false
	}
}

func Operate(ctx context.Context, id int64, administrator *models.User, input OrderOperation) error {
	action := input.Action
	fulfillment := input.Fulfillment()
	if !fulfillment && action != CancelOrder {
		return catalog.Invalid("action", lang.Get(ctx, "Select a valid operation."))
	}
	if !fulfillment {
		input.RequestKey = ""
	}
	return retryOrderWrite(ctx, func(ctx context.Context) error {
		required := adminaccess.OrdersWrite
		if fulfillment {
			required = adminaccess.OrdersStatus
		}
		actor, err := lockOrderActor(ctx, administrator, required)
		if err != nil {
			return err
		}
		order, err := Orders.LockForUpdate().Find[Order](ctx, id)
		if err != nil {
			return err
		}
		operation := input
		pickup := order.Snapshot.V.Shipping.Kind == Pickup
		if pickup && action == RecordShipment {
			operation.TrackingDetails = TrackingDetails{Revision: operation.Revision}
		}
		tracking, reason := operation.TrackingDetails, operation.Reason
		if fulfillment {
			previous, err := Events.WhereEq("order_id", id).WhereEq("request_key", operation.RequestKey).First[Event](ctx)
			if err == nil {
				if operation.matches(previous) {
					return nil
				}
				return catalog.Invalid("request_key", lang.Get(ctx, "This request is already linked to another operation."))
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if action == UpdateTracking && pickup {
				return catalog.Invalid("action", lang.Get(ctx, "Select a valid operation."))
			}
			if !pickup && (action == RecordShipment || action == UpdateTracking) && strings.TrimSpace(tracking.Carrier) == "" {
				return catalog.Invalid("tracking_carrier", lang.Get(ctx, "Fill in this field."))
			}
			if tracking.Revision == nil || *tracking.Revision != order.TrackingRevision {
				return catalog.Invalid("tracking_revision", lang.Get(ctx, "Tracking details changed. Reload the page and try again."))
			}
		} else {
			done, err := Events.WhereEq("order_id", id).WhereEq("action", action).Exists(ctx)
			if err != nil || done {
				return err
			}
		}
		if err := order.checkRevisions(ctx, operation.StatusRevision, operation.CommercialRevision); err != nil {
			return err
		}
		if order.Status != "placed" {
			return catalog.Invalid("action", lang.Get(ctx, "The order has already been cancelled."))
		}
		if action == UpdateTracking {
			status, err := OrderStatuses.Find[OrderStatus](ctx, order.DisplayStatusID)
			if err != nil {
				return err
			}
			if status.Role == StatusCompleted {
				return catalog.Invalid("action", lang.Get(ctx, "The order is already complete."))
			}
			return updateTracking(ctx, order, actor, tracking, reason, operation.RequestKey)
		}
		now := date.Now(ctx)
		var values db.Values
		var nextRole string
		switch action {
		case RecordPreparation:
			if order.FulfillmentStatus != "pending" || order.PaymentStatus == StatusRefunded {
				return catalog.Invalid("action", lang.Get(ctx, "Order preparation cannot be started."))
			}
			nextRole = StatusPreparing
			values = db.Values{"fulfillment_status": nextRole}
		case RecordShipment:
			if order.FulfillmentStatus != StatusPreparing {
				return catalog.Invalid("action", lang.Get(ctx, "Start order preparation before shipping."))
			}
			if order.Snapshot.V.Payment.Kind == OnlineCheckout && order.PaymentStatus != "paid" {
				return catalog.Invalid("action", lang.Get(ctx, "Wait for online payment confirmation before shipping."))
			}
			if order.Snapshot.V.Payment.Kind == OnlineCheckout {
				attemptIDs := PaymentAttempts.WhereEq("order_id", id).Select("id")
				refundHold, err := PaymentRefunds.WhereIn("attempt_id", attemptIDs).WhereIn("state", []string{"queued", "pending", "review"}).Exists(ctx)
				if err != nil {
					return err
				}
				if refundHold {
					return catalog.Invalid("action", lang.Get(ctx, "Wait for the refund result before shipping."))
				}
			}
			if err := order.checkWork(ctx, true, operation.Override, reason); err != nil {
				return err
			}
			if operation.Override {
				reason = "Deroga spedizione · " + reason
			}
			settings, err := LoadSettings(ctx)
			if err != nil {
				return err
			}
			if !pickup && settings.OrderRules.V.TrackingRequired && strings.TrimSpace(tracking.Code) == "" {
				return catalog.Invalid("tracking", lang.Get(ctx, "Enter the tracking number."))
			}
			nextRole = StatusShipped
			order.TrackingCode, order.TrackingCarrier, order.TrackingURL = tracking.Code, tracking.Carrier, tracking.URL
			values = db.Values{"fulfillment_status": nextRole, "shipped_at": now, "tracking_code": tracking.Code,
				"tracking_carrier": tracking.Carrier, "tracking_url": tracking.URL}
		case RecordDelivery:
			if order.FulfillmentStatus != "shipped" {
				return catalog.Invalid("action", lang.Get(ctx, "Record the shipment first."))
			}
			nextRole = StatusDelivered
			values = db.Values{"fulfillment_status": nextRole, "delivered_at": now}
		case CancelOrder:
			if order.Snapshot.V.Payment.Kind == OnlineCheckout {
				return catalog.Invalid("action", lang.Get(ctx, "The online order will be cancelled when the provider confirms expiry."))
			}
			if order.PaymentStatus != "pending" || !order.Unshipped() {
				return catalog.Invalid("action", lang.Get(ctx, "You can only cancel unpaid, unshipped orders here."))
			}
			skipped, err := restoreStock(ctx, order, stockCancelled)
			if err != nil {
				return err
			}
			if len(skipped) > 0 {
				reason += "\nGiacenza non ripristinata per articoli rimossi: " + strings.Join(skipped, ", ")
			}
			nextRole = StatusCancelled
			values = db.Values{"status": nextRole, "cancelled_at": now}
		}
		var target *OrderStatus
		if nextRole != "" {
			status, err := statusForRole(ctx, nextRole)
			if err != nil {
				return err
			}
			target = &status
		}
		if err := writeOrderTransition(ctx, order, values, target, &actor.ID); err != nil {
			return err
		}
		if action == CancelOrder {
			if err := queueOutcomeNotice(ctx, order, StatusCancelled); err != nil {
				return err
			}
		} else if action != RecordPreparation {
			if err := queueFulfillmentNotice(ctx, order, action); err != nil {
				return err
			}
		}
		return recordOrderEvent(ctx, order, actor, action, reason, 0, operation.RequestKey)
	})
}

func (operation OrderOperation) matches(previous Event) bool {
	if operation.Override && operation.Action == RecordShipment {
		operation.Reason = "Deroga spedizione · " + operation.Reason
	}
	if previous.Action != operation.Action || previous.Note != operation.Reason {
		return false
	}
	if operation.Action != RecordShipment && operation.Action != UpdateTracking {
		return true
	}
	tracking := FulfillmentTracking{Carrier: operation.Carrier, Code: operation.Code, URL: operation.URL}
	return previous.Tracking != nil && previous.Tracking.V == tracking
}

func lockOrderActor(ctx context.Context, administrator *models.User, required adminaccess.Permission) (EventActor, error) {
	if _, err := adminaccess.LockActor(ctx, administrator, required); err != nil {
		return EventActor{}, err
	}
	name, err := db.Table("users").WhereEq("id", administrator.ID).Value[string](ctx, "name")
	return EventActor{ID: administrator.ID, Name: name}, err
}

func AddOrderNote(ctx context.Context, id int64, actor EventActor, key, body string) error {
	return retryOrderWrite(ctx, func(ctx context.Context) error {
		if _, err := Orders.Select("id").LockForUpdate().Find[struct{ ID int64 }](ctx, id); err != nil {
			return err
		}
		events := Events.WhereEq("order_id", id)
		previous, err := events.WhereEq("request_key", key).Select("action", "administrator_id", "note").First[Event](ctx)
		if err == nil {
			if previous.Action == RecordNote && previous.AdministratorID != nil && *previous.AdministratorID == actor.ID && previous.Note == body {
				return nil
			}
			return catalog.Invalid("request_key", lang.Get(ctx, "This request is already linked to another operation."))
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		sequence, err := events.WhereEq("action", RecordNote).Count(ctx)
		if err != nil {
			return err
		}
		return Events.Insert(ctx, db.Values{"order_id": id, "admin_id": actor.ID, "administrator_id": actor.ID, "administrator_name": actor.Name,
			"action": RecordNote, "sequence": sequence + 1, "note": body, "request_key": key, "created_at": date.Now(ctx)})
	})
}

func recordOrderEvent(ctx context.Context, order Order, actor EventActor, action, note string, sequence int64, key string) error {
	values := db.Values{"order_id": order.ID, "admin_id": actor.ID, "administrator_id": actor.ID, "administrator_name": actor.Name,
		"action": action, "sequence": sequence, "note": note, "created_at": date.Now(ctx)}
	if key != "" {
		values["request_key"] = key
	}
	switch action {
	case RecordShipment, RecordDelivery, UpdateTracking:
		values["fulfillment_tracking"] = db.NewJSON(FulfillmentTracking{
			Carrier: order.TrackingCarrier, Code: order.TrackingCode, URL: order.TrackingURL,
		})
	}
	return Events.Insert(ctx, values)
}

func updateTracking(ctx context.Context, order Order, actor EventActor, tracking TrackingDetails, reason, key string) error {
	if order.Status != "placed" || (order.FulfillmentStatus != StatusShipped && order.FulfillmentStatus != StatusDelivered) {
		return catalog.Invalid("action", lang.Get(ctx, "Record the shipment first."))
	}
	if order.TrackingCode == tracking.Code && order.TrackingCarrier == tracking.Carrier && order.TrackingURL == tracking.URL {
		return nil
	}
	order.TrackingCode, order.TrackingCarrier, order.TrackingURL = tracking.Code, tracking.Carrier, tracking.URL
	order.TrackingRevision++
	if _, err := Orders.WhereEq("id", order.ID).Update(ctx, db.Values{"tracking_code": tracking.Code,
		"tracking_carrier": tracking.Carrier, "tracking_url": tracking.URL, "tracking_revision": order.TrackingRevision}); err != nil {
		return err
	}
	if err := recordOrderEvent(ctx, order, actor, UpdateTracking, reason, order.TrackingRevision, key); err != nil {
		return err
	}
	return queueFulfillmentNotice(ctx, order, mails.Tracking)
}
