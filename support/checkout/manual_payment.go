package checkout

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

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
	return retryOrderWrite(ctx, func(ctx context.Context) error {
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
			return catalog.Invalid("payment_reference", "Per questo ordine è già stato registrato un incasso con un altro riferimento.")
		}
		if order.Status != "placed" {
			return catalog.Invalid("action", "L’ordine è già annullato.")
		}
		if order.GrossCents == 0 {
			return catalog.Invalid("action", "Nessun importo da incassare.")
		}
		if commercialRevision == nil || *commercialRevision != order.CommercialRevision {
			return catalog.Invalid("commercial_revision", "Il totale dell’ordine è cambiato. Ricarica la pagina e riprova.")
		}
		if statusRevision == nil || *statusRevision != order.StatusRevision {
			return staleOrderStatus()
		}
		method := order.Snapshot.V.Payment.Kind
		if !IsPayment(method) {
			return catalog.Invalid("action", "Puoi registrare manualmente solo bonifici e contrassegni.")
		}
		if order.PaymentStatus != "pending" {
			return catalog.Invalid("action", "Il pagamento è già registrato.")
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
		if err := supersedeNotices(ctx, Receipts.WhereEq("order_id", id).WhereEq("kind", ReceiptKind)); err != nil {
			return err
		}
		order.PaymentStatus = "paid"
		if err := queueOrderNotices(ctx, order, mails.Payment); err != nil {
			return err
		}
		return recordOrderEvent(ctx, order, actor, RecordPayment, note, 0, "")
	})
}
