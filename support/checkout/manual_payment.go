package checkout

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/mails"
	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
)

var manualPayments = db.Table("shop_order_manual_payments")

type ManualPayment struct {
	AmountCents       int64     `json:"amount_cents,string"`
	Currency          string    `json:"currency"`
	MethodCode        string    `json:"method_code"`
	Reference         string    `json:"reference"`
	AdministratorID   int64     `json:"administrator_id"`
	AdministratorName string    `json:"administrator_name"`
	RecordedAt        time.Time `json:"recorded_at"`
}

func LoadManualPayment(ctx context.Context, id int64) (*ManualPayment, error) {
	payment, err := manualPayments.WhereEq("order_id", id).First[ManualPayment](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &payment, nil
}

func RecordManualPayment(ctx context.Context, id int64, administrator *models.User, reference, note string, commercialRevision, statusRevision *int64) error {
	return paymentTransaction(ctx, retryOrderWrite, func(ctx context.Context, confirm func(*db.Query)) error {
		operationlog.Observe(ctx, "payments.manual", id)
		actor, err := lockOrderActor(ctx, administrator, adminaccess.PaymentsCollect)
		if err != nil {
			return err
		}
		order, err := Orders.LockForUpdate().Find[Order](ctx, id)
		if err != nil {
			return err
		}
		previous, err := LoadManualPayment(ctx, id)
		if err != nil {
			return err
		}
		if previous != nil {
			if previous.Reference == reference {
				return nil
			}
			return catalog.Invalid("payment_reference", lang.Get(ctx, "Payment for this order was already recorded under a different reference."))
		}
		if order.Status != "placed" {
			return catalog.Invalid("action", lang.Get(ctx, "The order has already been cancelled."))
		}
		if order.GrossCents == 0 {
			return catalog.Invalid("action", lang.Get(ctx, "There is no amount to collect."))
		}
		if commercialRevision == nil || *commercialRevision != order.CommercialRevision {
			return catalog.Invalid("commercial_revision", lang.Get(ctx, "The order total changed. Reload the page and try again."))
		}
		if statusRevision == nil || *statusRevision != order.StatusRevision {
			return staleOrderStatus(ctx)
		}
		method := order.Snapshot.V.Payment.Kind
		if !IsPayment(method) {
			return catalog.Invalid("action", lang.Get(ctx, "Only bank transfers and cash on delivery payments can be recorded manually."))
		}
		if order.PaymentStatus != "pending" {
			return catalog.Invalid("action", lang.Get(ctx, "This payment is already recorded."))
		}
		currency := order.Snapshot.V.Currency
		if currency == "" {
			currency = "EUR"
		}
		now := date.Now(ctx)
		if err := manualPayments.Insert(ctx, db.Values{
			"order_id": id, "amount_cents": order.GrossCents, "currency": currency, "method_code": method,
			"reference": reference, "administrator_id": actor.ID, "administrator_name": actor.Name, "recorded_at": now,
		}); err != nil {
			return err
		}
		if err := settlePayment(ctx, order, &administrator.ID); err != nil {
			return err
		}
		settings, err := LoadNotificationSettings(ctx)
		if err != nil {
			return err
		}
		pending, err := discardPending(ctx, Receipts.WhereEq("order_id", id).WhereEq("kind", ReceiptKind).WhereEq("revision", order.CommercialRevision))
		if err != nil {
			return err
		}
		order.PaymentStatus = "paid"
		kind := mails.Payment
		if pending > 0 && !settings.Payment {
			kind = ReceiptKind
		}
		if err := settings.queueNotices(ctx, order, kind); err != nil {
			return err
		}
		confirm(manualPayments.WhereEq("order_id", id).WhereEq("administrator_id", actor.ID).WhereEq("reference", reference).WhereEq("amount_cents", order.GrossCents))
		return recordOrderEvent(ctx, order, actor, RecordPayment, note, 0, "")
	})
}
