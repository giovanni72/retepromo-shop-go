package checkout

import (
	"app/support/shoplocale"
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/mail"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/mails"
	"app/support/adminaccess"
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
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
	StatusRefunded  = "refunded"
)

type OrderStatus struct {
	Production   bool   `json:"production"`
	LockEdits    bool   `json:"lock_edits"`
	Description  string `json:"description" db:"description"`
	Disabled     bool   `json:"disabled" db:"disabled"`
	Hidden       bool   `json:"hidden" db:"hidden"`
	IsDefault    bool   `json:"is_default" db:"is_default"`
	Notify       bool   `json:"notify" db:"notify"`
	SubjectIt    string `json:"subject_it" db:"subject_it"`
	SubjectEn    string `json:"subject_en" db:"subject_en"`
	BodyIt       string `json:"body_it" db:"body_it"`
	BodyEn       string `json:"body_en" db:"body_en"`
	Icon         string `json:"icon" db:"icon"`
	ShowSummary  bool   `json:"show_summary" db:"show_summary"`
	ShowTracking bool   `json:"show_tracking" db:"show_tracking"`
	ID           int64  `json:"id"`
	NameIT       string `json:"name_it" db:"name_it"`
	NameEN       string `json:"name_en" db:"name_en"`
	Color        string `json:"color"`
	Role         string `json:"role"`
	SortOrder    int    `json:"sort_order"`
	Revision     int64  `json:"revision"`
}

type StatusHistoryEntry struct {
	Role      string    `json:"role"`
	Comment   string    `json:"comment"`
	Notified  bool      `json:"notified"`
	AdminID   *int64    `json:"admin_id"`
	NameIT    string    `json:"name_it" db:"name_it"`
	NameEN    string    `json:"name_en" db:"name_en"`
	Color     string    `json:"color"`
	Revision  int64     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
}

type OrderView struct {
	PickupOrder     bool   `json:"pickup_order,omitempty"`
	CustomerPayment string `json:"customer_payment,omitempty"`
	CustomerProof   string `json:"customer_proof,omitempty"`
	Order
	Currency      string               `json:"currency"`
	DisplayStatus db.JSON[OrderStatus] `json:"display_status"`
}

func (view OrderView) CustomerReceipt() OrderView {
	if view.PickupOrder {
		view.TrackingCarrier, view.TrackingCode, view.TrackingURL = "", "", ""
	}
	if view.Status != "placed" || view.PaymentStatus != "pending" || view.GrossCents == 0 {
		view.Snapshot.V.Payment.Bank = nil
		view.Snapshot.V.Payment.Instructions = ""
		view.Snapshot.V.Payment.InstructionsEN = ""
	}
	return view
}

type CustomerSummary struct {
	ID                int64                `json:"id"`
	Reference         string               `json:"reference"`
	Status            string               `json:"status"`
	PaymentStatus     string               `json:"payment_status"`
	FulfillmentStatus string               `json:"fulfillment_status"`
	GrossCents        int64                `json:"gross_cents,string"`
	CreatedAt         time.Time            `json:"created_at"`
	Currency          string               `json:"currency"`
	PickupOrder       bool                 `json:"pickup_order,omitempty"`
	CustomerPayment   string               `json:"customer_payment"`
	CustomerProof     string               `json:"customer_proof,omitempty"`
	DisplayStatus     db.JSON[OrderStatus] `json:"display_status"`
}

// CustomerOrders lists a customer's orders, newest first, without their snapshots.
func CustomerOrders(ctx context.Context, customerID int64, configurator bool) *db.Query {
	return db.TableSub(CustomerStatus(ctx, Orders.WhereEq("customer_id", customerID).
		Select("id", "reference", "status", "payment_status", "fulfillment_status", "gross_cents", "created_at"), configurator), "receipts")
}

const OrderCurrency = "coalesce(nullif(snapshot->>'currency', ''), 'EUR')"
const PickupOrder = "coalesce(snapshot->'shipping'->>'kind'='pickup',false) AS pickup_order"

func CustomerStatus(ctx context.Context, query *db.Query, configurator bool) *db.Query {
	query = query.SelectRaw(PickupOrder)
	if !configurator {
		query = query.SelectRaw("'' AS customer_proof")
	} else {
		query = query.SelectRaw(`coalesce((SELECT CASE
 WHEN m.state='awaiting_confirmation' AND m.expires_at<=CURRENT_TIMESTAMP THEN 'expired'
 WHEN m.state='awaiting_confirmation' AND shop_orders.display_status_id=(SELECT id FROM shop_order_statuses WHERE role='completed') THEN ''
 ELSE m.state END FROM order_mockups m
 WHERE shop_orders.status='placed' AND m.order_id=shop_orders.id AND m.revision=shop_orders.commercial_revision AND m.state<>'none'
 AND EXISTS(SELECT 1 FROM shop_checkout_settings WHERE id=1 AND mockup_enabled)), '') AS customer_proof`)
	}
	query = query.SelectRaw(`CASE
 WHEN payment_status='refunded' THEN 'refunded'
 WHEN EXISTS(SELECT 1 FROM shop_payment_attempts a JOIN shop_payment_refunds r ON r.attempt_id=a.id WHERE a.order_id=shop_orders.id AND r.state IN ('queued','pending','review')) THEN 'refunding'
 WHEN payment_status='paid' THEN 'paid'
 WHEN gross_cents=0 OR status='cancelled' THEN 'free'
 WHEN snapshot->'payment'->>'kind'='cash_on_delivery' THEN CASE WHEN snapshot->'shipping'->>'kind'='pickup' THEN 'pickup' ELSE 'delivery' END
 WHEN snapshot->'payment'->>'kind'='bank_transfer' THEN 'bank'
 WHEN EXISTS(SELECT 1 FROM shop_payment_attempts a WHERE a.order_id=shop_orders.id AND (a.state IN ('processing','review','paid') OR a.cancel_requested_at IS NOT NULL)) THEN 'checking'
 ELSE 'pending' END AS customer_payment`)

	return query.SelectRaw(`(SELECT jsonb_build_object('id',s.id,'name_it',` + shoplocale.Column("s", "name", "s.name_it", shoplocale.Current(ctx)) + `,'name_en',s.name_en,'role',s.role,'production',s.production,'color',s.color)
FROM shop_order_statuses s WHERE (s.id=shop_orders.display_status_id AND NOT s.hidden) OR
(s.role='preparing' AND EXISTS (SELECT 1 FROM shop_order_statuses h WHERE h.id=shop_orders.display_status_id AND h.hidden))) AS display_status`).SelectRaw(OrderCurrency + " AS currency")
}

func WithStatus(query *db.Query) *db.Query {
	return query.SelectRaw(PickupOrder).
		SelectRaw(`(SELECT to_jsonb(s) FROM shop_order_statuses AS s WHERE s.id=shop_orders.display_status_id) AS display_status`).
		SelectRaw(OrderCurrency + " AS currency")
}

func StatusChoices(ctx context.Context, onlyManual bool) ([]OrderStatus, error) {
	query := OrderStatuses
	if onlyManual {
		query = query.WhereEq("disabled", false).WhereRaw("lower(trim(name_it)) <> 'pagato' AND lower(trim(name_en)) <> 'paid'").WhereIn("role", []string{StatusAwaiting, StatusCustom, StatusPreparing})
	}
	return query.OrderBy("sort_order").OrderBy("id").Get[OrderStatus](ctx)
}

func (s OrderStatus) Manual() bool {
	return !s.Disabled && !PaymentLabel(s.NameIT, s.NameEN) && (s.Role == StatusAwaiting || s.Role == StatusCustom || s.Role == StatusPreparing)
}

func PaymentLabel(it, en string) bool {
	return strings.EqualFold(strings.TrimSpace(it), "pagato") || strings.EqualFold(strings.TrimSpace(en), "paid")
}

func (o Order) Unshipped() bool {
	return o.FulfillmentStatus == "pending" || o.FulfillmentStatus == StatusPreparing
}

func (order Order) checkRevisions(ctx context.Context, status, commercial *int64) error {
	if status == nil || *status != order.StatusRevision {
		return staleOrderStatus(ctx)
	}
	if commercial == nil || *commercial != order.CommercialRevision {
		return catalog.Invalid("commercial_revision", lang.Get(ctx, "The order changed. Reload the page and try again."))
	}
	return nil
}

type StatusChange struct {
	Override       bool   `json:"override"`
	Comment        string `json:"comment"`
	Notify         bool   `json:"notify"`
	IncludeComment bool   `json:"include_comment"`
}

func SetOrderStatus(ctx context.Context, id, statusID int64, revision, commercial *int64, actor EventActor, change StatusChange) error {
	var invalid validation.Errors
	catalog.CheckText(ctx, &invalid, "comment", change.Comment, 1500, false, true)
	if len(invalid) > 0 {
		return &web.InputError{Fields: invalid}
	}
	return retryOrderWrite(ctx, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, adminaccess.OrdersStatus); err != nil {
			return err
		}
		order, err := Orders.LockForUpdate().Find[Order](ctx, id)
		if err != nil {
			return err
		}
		if err := order.checkRevisions(ctx, revision, commercial); err != nil {
			return err
		}
		target, err := OrderStatuses.SharedLock().Find[OrderStatus](ctx, statusID)
		if errors.Is(err, sql.ErrNoRows) {
			return catalog.Invalid("status_id", lang.Get(ctx, "Select an available status."))
		}
		if err != nil {
			return err
		}
		if target.Role == StatusCompleted {
			if order.Status != "placed" || order.FulfillmentStatus != StatusDelivered || target.Disabled {
				return catalog.Invalid("status_id", lang.Get(ctx, "Record delivery first."))
			}
			if order.GrossCents > 0 && order.PaymentStatus != "paid" {
				return catalog.Invalid("status_id", lang.Get(ctx, "Record receipt of payment first."))
			}
		} else if order.Status != "placed" || !order.Unshipped() || !target.Manual() {
			return catalog.Invalid("status_id", lang.Get(ctx, "Use the corresponding order action for this status."))
		}
		if target.Role == StatusAwaiting && order.PaymentStatus != "pending" {
			return catalog.Invalid("status_id", lang.Get(ctx, "This payment is already recorded."))
		}
		if change.Notify && (!target.Notify || target.Hidden || order.Snapshot.V.Email == "") {
			return catalog.Invalid("status_id", lang.Get(ctx, "Notifications are unavailable for this status or recipient."))
		}
		if order.DisplayStatusID == target.ID {
			return catalog.Invalid("status_id", lang.Get(ctx, "Select a different status."))
		}
		if target.Production {
			if err := order.checkWork(ctx, false, change.Override, change.Comment); err != nil {
				return err
			}
			if change.Override {
				change.Comment = "Deroga produzione · " + change.Comment
				change.IncludeComment = false
			}
		}
		values := db.Values{}
		preparing := (target.Role == StatusPreparing || target.Production) && order.FulfillmentStatus == "pending"
		if preparing {
			if order.PaymentStatus == StatusRefunded {
				return catalog.Invalid("status_id", lang.Get(ctx, "Order preparation cannot be started."))
			}
			values["fulfillment_status"] = StatusPreparing
		}
		if err := writeOrderTransition(ctx, order, values, &target, &actor.ID); err != nil {
			return err
		}
		if change.Comment != "" || change.Notify {
			if _, err := OrderStatusHistory.WhereEq("order_id", id).WhereEq("revision", order.StatusRevision+1).Update(ctx, db.Values{"comment": change.Comment, "notified": change.Notify}); err != nil {
				return err
			}
		}
		if change.Notify {
			if err := queueStatusChange(ctx, order, target, change); err != nil {
				return err
			}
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
	if values["gross_cents"] == int64(0) {
		target, err = statusForRole(ctx, StatusPreparing)
	} else if payment.InitialStatusID == nil {
		target, err = OrderStatuses.WhereEq("is_default", true).SharedLock().First[OrderStatus](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			role := StatusAwaiting
			if payment.Kind == CashOnDelivery {
				role = StatusPreparing
			}
			target, err = statusForRole(ctx, role)
		}
	} else {
		target, err = OrderStatuses.SharedLock().Find[OrderStatus](ctx, *payment.InitialStatusID)
	}
	if err != nil {
		return 0, err
	}
	if !target.Manual() || target.Production {
		return 0, catalog.Invalid("review", lang.Get(ctx, "The initial status for this payment method is unavailable."))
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

func staleOrderStatus(ctx context.Context) error {
	return catalog.Invalid("status_revision", lang.Get(ctx, "The order status changed. Reload the page and try again."))
}

func ValidStatusColor(color string) bool {
	return len(color) == 7 && color[0] == '#' && !strings.ContainsFunc(color[1:], func(c rune) bool {
		return (c < '0' || c > '9') && (c < 'a' || c > 'f')
	})
}

func statusReplacer(reference, status, customer string) *strings.Replacer {
	customer = strings.Join(strings.Fields(customer), " ")
	return strings.NewReplacer("{ordine}", reference, "{order}", reference, "{stato}", status, "{state}", status, "{cliente}", customer, "{client}", customer)
}

func queueStatusChange(ctx context.Context, order Order, target OrderStatus, change StatusChange) error {
	settings, err := LoadNotificationSettings(ctx)
	if err != nil {
		return err
	}
	snapshot := order.Snapshot.V
	locale := snapshot.CustomerLocale(settings.Locale)
	payload, err := buildNotification(ctx, order, mails.StatusChange, locale, mail.Addr(snapshot.Email, snapshot.Name))
	if err != nil {
		return err
	}
	name, subject, body := target.NameIT, target.SubjectIt, target.BodyIt
	if locale == "en" {
		name, subject, body = target.NameEN, target.SubjectEn, target.BodyEn
	}
	if locale != "it" && locale != "en" {
		fields, err := OrderStatuses.WhereEq("id", target.ID).SelectRaw("COALESCE(localized_text->?->>'name','') AS name,COALESCE(localized_text->?->>'subject','') AS subject,COALESCE(localized_text->?->>'description','') AS body", locale, locale, locale).First[struct{ Name, Subject, Body string }](ctx)
		if err != nil {
			return err
		}
		if fields.Name != "" {
			name = fields.Name
		}
		if fields.Subject != "" {
			subject = fields.Subject
		}
		if fields.Body != "" {
			body = fields.Body
		}
	}
	if strings.TrimSpace(subject) == "" {
		subject = "{ordine} · {stato}"
	}
	if strings.TrimSpace(body) == "" {
		body = lang.Get(shoplocale.Recorded(ctx, shoplocale.For(ctx), locale), "Order {ordine} · {stato}")
	}
	replace := statusReplacer(order.Reference, name, snapshot.Name)
	n := payload.Notice
	n.StatusSubject = strings.TrimSpace(target.Icon + " " + replace.Replace(subject))
	n.StatusBody = replace.Replace(body)
	if change.IncludeComment {
		n.StatusBody += "\n\n" + change.Comment
	}
	n.ShowSummary = target.ShowSummary
	if !target.ShowTracking {
		n.TrackingURL = ""
	}
	return enqueueNotice(ctx, order, mails.StatusChange, "", order.StatusRevision+1, payload)
}

const (
	NeedsPayment    = "customer_payment IN ('pending','bank')"
	NeedsProof      = "customer_proof='awaiting_confirmation'"
	ProcessingOrder = "status='placed' AND (display_status->>'role'='preparing' OR (display_status->>'production')::boolean)"
)

type CustomerOrderCounts struct {
	Payment    int64 `json:"payment"`
	Proof      int64 `json:"proof"`
	Processing int64 `json:"processing"`
}

func CustomerCounts(ctx context.Context, q *db.Query) (CustomerOrderCounts, error) {
	return q.SelectRaw("count(*) FILTER(WHERE " + NeedsPayment + ") AS payment,count(*) FILTER(WHERE " + NeedsProof + ") AS proof,count(*) FILTER(WHERE " + ProcessingOrder + ") AS processing").First[CustomerOrderCounts](ctx)
}
