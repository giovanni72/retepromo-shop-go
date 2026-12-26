package checkout

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/textproto"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/mail"

	"app/mails"
	"app/services"
	"app/support/catalog"
)

var Receipts = db.Table("shop_order_receipts")

const ReceiptAttempts = mails.ReceiptAttempts
const TestReceiptAttempts = 3
const ReceiptKind = "receipt"
const paidOfflineReceiptSequence int64 = 1

func (order Order) ReceiptSequence() int64 {
	if order.PaymentStatus == "paid" && IsPayment(order.Snapshot.V.Payment.Kind) {
		return paidOfflineReceiptSequence
	}
	return 0
}

type Receipt struct {
	DiscardedAt            *time.Time                    `json:"discarded_at"`
	ID                     int64                         `json:"id"`
	OrderID                *int64                        `json:"order_id"`
	ConfirmationCustomerID *int64                        `json:"-"`
	Kind                   string                        `json:"kind"`
	Revision               int64                         `json:"revision"`
	Sequence               int64                         `json:"-"`
	Attempts               int                           `json:"attempts"`
	AttemptLimit           int                           `json:"attempt_limit"`
	SentAt                 *time.Time                    `json:"sent_at"`
	MessageID              string                        `json:"-"`
	Payload                *db.JSON[notificationPayload] `json:"-"`
}

var NotificationAttempts = db.Table("shop_order_notification_attempts")

func SendReceipts(ctx context.Context) error {
	if err := recoverReceiptAttempts(ctx); err != nil {
		return err
	}
	paused, err := mails.DeliveryPaused(ctx)
	if err != nil || paused {
		return err
	}
	var failures []error
	for i := 0; i < 10; i++ {
		operation, found, err := claimReceipt(ctx)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if !found {
			break
		}
		if err := deliverReceipt(ctx, operation); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func recoverReceiptAttempts(ctx context.Context) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		tokens, err := db.Select[string](ctx, `SELECT a.token FROM shop_order_notification_attempts a
			JOIN shop_order_receipts n ON n.id = a.notification_id
			WHERE a.outcome = 'sending' AND (n.lease_until IS NULL OR n.lease_until <= ? OR n.lease_token IS DISTINCT FROM a.token)
			ORDER BY a.started_at, a.token LIMIT 20 FOR UPDATE OF n SKIP LOCKED`, now)
		if err != nil || len(tokens) == 0 {
			return err
		}
		if _, err := NotificationAttempts.WhereIn("token", tokens).Update(ctx, db.Values{"outcome": "unknown", "finished_at": now}); err != nil {
			return err
		}
		_, err = Receipts.WhereIn("lease_token", tokens).WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
		}).Update(ctx, db.Values{"lease_token": nil, "lease_until": nil})
		return err
	})
}

type receiptAttempt struct {
	Receipt
	Token string
}

func claimReceipt(ctx context.Context) (receiptAttempt, bool, error) {
	var item receiptAttempt
	err := db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		receipt, err := Receipts.WhereNull("sent_at").WhereNull("discarded_at").WhereColumn("attempts", "<", "attempt_limit").
			Where("next_attempt_at", "<=", now).WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
		}).WhereNotExists(priorOrderNoticeInFlight(now)).
			WhereNotExists(db.Table("shop_order_receipts AS prior_confirmation").
				WhereColumn("prior_confirmation.confirmation_customer_id", "=", "shop_order_receipts.confirmation_customer_id").
				WhereColumn("prior_confirmation.id", "<", "shop_order_receipts.id").
				Where("prior_confirmation.lease_until", ">", now)).
			WhereNotExists(PaymentRefunds.Join("shop_payment_attempts", "shop_payment_attempts.id", "=", "shop_payment_refunds.attempt_id").
				WhereColumn("shop_payment_attempts.order_id", "=", "shop_order_receipts.order_id").
				WhereEq("shop_order_receipts.kind", ReceiptKind).
				WhereIn("shop_payment_refunds.state", []string{"queued", "pending", "review"})).
			OrderBy("next_attempt_at").OrderBy("id").SkipLocked().First[Receipt](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		receipt.Attempts++
		item = receiptAttempt{Receipt: receipt, Token: rand.Text()}
		if _, err := NotificationAttempts.WhereEq("notification_id", receipt.ID).WhereEq("outcome", "sending").
			Update(ctx, db.Values{"outcome": "unknown", "finished_at": now}); err != nil {
			return err
		}
		if _, err := Receipts.WhereEq("id", receipt.ID).Update(ctx, db.Values{"lease_token": item.Token,
			"lease_until": now.Add(5 * time.Minute), "attempts": receipt.Attempts}); err != nil {
			return err
		}
		return NotificationAttempts.Insert(ctx, db.Values{"token": item.Token, "notification_id": receipt.ID, "number": receipt.Attempts, "started_at": now})
	})
	return item, item.ID != 0, err
}

func priorOrderNoticeInFlight(now time.Time) *db.Query {
	return db.Table("shop_order_receipts AS previous").
		WhereColumn("previous.order_id", "=", "shop_order_receipts.order_id").Where("previous.lease_until", ">", now).
		WhereGroup(func(q *db.Query) *db.Query {
			return q.WhereGroup(func(commercial *db.Query) *db.Query {
				return commercial.WhereIn("previous.kind", []string{ReceiptKind, mails.StaffOrder}).WhereGroup(func(followup *db.Query) *db.Query {
					return followup.WhereColumn("previous.revision", "<", "shop_order_receipts.revision").
						OrWhereRaw(`previous.kind = ? AND (shop_order_receipts.kind <> ? OR previous.sequence < shop_order_receipts.sequence)`,
							ReceiptKind, ReceiptKind).
						OrWhereGroup(func(newer *db.Query) *db.Query {
							return newer.WhereIn("shop_order_receipts.kind", []string{StatusCancelled, StatusRefunded, mails.StaffCancel,
								mails.Payment, mails.Shipment, mails.Tracking, mails.Delivery})
						})
				})
			}).OrWhereGroup(func(shipping *db.Query) *db.Query {
				return shipping.WhereIn("previous.kind", fulfillmentNoticeKinds).WhereIn("shop_order_receipts.kind", fulfillmentNoticeKinds)
			}).OrWhereGroup(func(afterPayment *db.Query) *db.Query {
				return afterPayment.WhereEq("previous.kind", mails.Payment).WhereGroup(func(next *db.Query) *db.Query {
					return next.WhereEq("shop_order_receipts.kind", StatusRefunded).
						OrWhereRaw("shop_order_receipts.kind = ? AND shop_order_receipts.sequence = ?", ReceiptKind, paidOfflineReceiptSequence)
				})
			})
		})
}

func deliverReceipt(ctx context.Context, item receiptAttempt) error {
	ctx = db.Writer(ctx)
	claim := Receipts.WhereEq("id", item.ID).WhereEq("lease_token", item.Token)
	current, err := claim.Where("lease_until", ">", date.Now(ctx)).Select("discarded_at").First[struct {
		DiscardedAt *time.Time
	}](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	discarded := current.DiscardedAt != nil
	if !discarded {
		discarded, err = sendReceipt(ctx, item.Receipt)
	}
	now := date.Now(ctx)
	values := db.Values{"lease_token": nil, "lease_until": nil}
	outcome := "accepted"
	if discarded {
		values["discarded_at"] = now
		outcome = "obsolete"
	} else if err == nil {
		values["sent_at"], values["discarded_at"] = now, nil
	} else if errors.Is(err, mails.ErrSMTPPaused) {
		values["attempt_limit"] = item.AttemptLimit + 1
		values["next_attempt_at"] = now.Add(time.Minute)
		outcome, err = "paused", nil
	} else {
		outcome = failedReceiptOutcome(err)
		if outcome == "permanent" || outcome == "invalid" {
			values["attempt_limit"] = item.Attempts
		} else {
			values["next_attempt_at"] = now.Add(receiptRetryDelay(item.Receipt))
		}
	}
	if item.Kind == ConfirmationKind && (discarded || outcome == "accepted") {
		values["payload"] = db.Raw("payload - 'ConfirmationCiphertext'")
	}
	writeErr := db.Transaction(ctx, func(ctx context.Context) error {
		count, err := claim.Where("lease_until", ">", now).Update(ctx, values)
		if err != nil || count == 0 {
			return err
		}
		_, err = NotificationAttempts.WhereEq("token", item.Token).
			Update(ctx, db.Values{"outcome": outcome, "finished_at": now})
		return err
	})
	if err != nil {
		err = fmt.Errorf("email %d: %w", item.ID, err)
	}
	return errors.Join(err, writeErr)
}

func failedReceiptOutcome(err error) string {
	var reply *textproto.Error
	var network net.Error
	switch {
	case errors.Is(err, mails.ErrInvalidMessage):
		return "invalid"
	case errors.As(err, &reply) && reply.Code >= 500 && reply.Code < 600:
		return "permanent"
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &network) && network.Timeout()):
		return "timeout"
	default:
		return "transient"
	}
}

func receiptRetryDelay(receipt Receipt) time.Duration {
	limit := ReceiptAttempts
	if receipt.Kind == EmailTestKind {
		limit = TestReceiptAttempts
	}
	cycleStart := max(receipt.AttemptLimit-limit, 0)
	return time.Minute * time.Duration(1<<min(max(receipt.Attempts-cycleStart-1, 0), limit-1))
}

func sendReceipt(ctx context.Context, receipt Receipt) (bool, error) {
	if receipt.Kind == EmailTestKind {
		if receipt.Payload == nil {
			return false, mails.ErrInvalidMessage
		}
		payload := receipt.Payload.V
		err := sendNotification(mails.WithSMTPRevision(ctx, payload.SMTPRevision), receipt.MessageID, payload)
		if errors.Is(err, mails.ErrSMTPRevision) {
			return true, nil
		}
		return false, err
	}
	if receipt.Kind == ConfirmationKind {
		return sendConfirmation(ctx, receipt)
	}
	order, err := Orders.Find[Order](ctx, *receipt.OrderID)
	if err != nil {
		return false, err
	}
	switch receipt.Kind {
	case mails.StatusChange:
		if order.StatusRevision != receipt.Sequence || order.CommercialRevision != receipt.Revision {
			return true, nil
		}
	case StatusCancelled:
		if order.Status != "cancelled" || order.PaymentStatus == StatusRefunded {
			return true, nil
		}
	case StatusRefunded:
		if order.PaymentStatus != StatusRefunded {
			return true, nil
		}
	case ReceiptKind:
		if order.Status == "cancelled" || order.PaymentStatus == StatusRefunded ||
			order.CommercialRevision != receipt.Revision || order.ReceiptSequence() != receipt.Sequence {
			return true, nil
		}
	case mails.StaffOrder:
		if order.Status == "cancelled" || order.CommercialRevision != receipt.Revision {
			return true, nil
		}
	case mails.Payment:
		if order.PaymentStatus != "paid" {
			return true, nil
		}
	case mails.Tracking:
		if receipt.Sequence != order.TrackingRevision {
			return true, nil
		}
	}
	var payload notificationPayload
	if receipt.Payload != nil && (receipt.Kind != mails.Payment || receipt.Payload.V.Receipt != nil) {
		payload = receipt.Payload.V
		if order.CommercialRevision == receipt.Revision {
			payload.addOrderSummary(order)
		}
	} else {
		snapshot := order.Snapshot.V
		locale, recipient := snapshot.CustomerLocale("it"), mail.Addr(snapshot.Email, snapshot.Name)
		if receipt.Payload != nil {
			locale, recipient = receipt.Payload.V.Locale, receipt.Payload.V.Recipient
		}
		payload, err = buildNotification(ctx, order, receipt.Kind, locale, recipient)
		if err != nil {
			return false, err
		}
	}
	return false, sendNotification(ctx, receipt.MessageID, payload)
}

func sendNotification(ctx context.Context, messageID string, payload notificationPayload) error {
	layout, err := mails.LoadLayout(ctx)
	if err != nil {
		return err
	}
	mailable := payload.mailable(ctx, layout)
	if mailable == nil || payload.Recipient.Email == "" {
		return mails.ErrInvalidMessage
	}
	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	mailbox := mail.To(payload.Recipient)
	return sendMailable(sendCtx, messageID, mailbox, mailable)
}

func sendMailable(ctx context.Context, messageID string, mailbox *mail.Mailer, mailable mail.Mailable) error {
	email, err := mailbox.Render(ctx, mailable)
	if err != nil {
		return errors.Join(mails.ErrInvalidMessage, err)
	}
	email.ID = messageID
	return mailbox.SendEmail(ctx, email)
}

func sendConfirmation(ctx context.Context, receipt Receipt) (bool, error) {
	if receipt.Payload == nil {
		return false, mails.ErrInvalidMessage
	}
	payload := receipt.Payload.V
	current, err := db.Table("customer_email_confirmations AS confirmation").
		Join("customers AS c", "c.id", "=", "confirmation.customer_id").
		WhereEq("confirmation.customer_id", *receipt.ConfirmationCustomerID).
		WhereEq("confirmation.digest", payload.ConfirmationDigest).
		WhereEq("confirmation.email", payload.Recipient.Email).WhereColumn("confirmation.email", "=", "c.email").
		WhereEq("c.active", false).Where("confirmation.expires_at", ">", date.Now(ctx)).Exists(ctx)
	if err != nil || !current {
		return !current && err == nil, err
	}
	if !mails.ManagedMailer(ctx) {
		return false, mails.ErrSMTPInactive
	}
	revision, err := services.From(ctx).SMTP.TestRevision(ctx)
	if err != nil {
		return false, err
	}
	link, err := crypt.DecryptString(ctx, payload.ConfirmationCiphertext)
	if err != nil {
		return false, err
	}
	sendCtx, cancel := context.WithTimeout(mails.WithSMTPRevision(ctx, revision), 30*time.Second)
	defer cancel()
	layout, err := mails.LoadLayout(ctx)
	if err != nil {
		return false, err
	}
	return false, sendMailable(sendCtx, receipt.MessageID, mail.To(payload.Recipient),
		mails.CustomerActivation{Layout: layout, URL: link, Locale: payload.Locale})
}

func queueOutcomeNotice(ctx context.Context, order Order, kind string) error {
	previous := Receipts.WhereEq("order_id", order.ID)
	if order.Unshipped() {
		cases, err := Returns.WhereEq("order_id", order.ID).WhereEq("kind", "cancel").WhereIn("stage", []string{"new", "waiting", "approved", "refund"}).LockForUpdate().Get[ReturnCase](ctx)
		if err != nil {
			return err
		}
		for _, c := range cases {
			c.Stage = "closed"
			if _, err := recordReturnEvent(ctx, order, c.ID, nil, "closed", "Annullamento dell’ordine confermato.", false, nil); err != nil {
				return err
			}
			if err := saveReturn(ctx, c, nil); err != nil {
				return err
			}
		}
	}
	if kind == StatusCancelled {
		if err := supersedeNotices(ctx, previous.WhereIn("kind", []string{ReceiptKind, mails.StaffOrder})); err != nil {
			return err
		}
		return queueOrderNotices(ctx, order, kind, mails.StaffCancel)
	}
	if err := supersedeNotices(ctx, previous.WhereIn("kind", []string{ReceiptKind, mails.Payment})); err != nil {
		return err
	}
	return queueOrderNotices(ctx, order, kind)
}

func QueueCurrentReceipt(ctx context.Context, id int64) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		order, err := Orders.LockForUpdate().Find[Order](ctx, id)
		if err != nil {
			return err
		}
		if order.Status != "placed" {
			return catalog.Invalid("email", lang.Get(ctx, "The summary is available for confirmed orders."))
		}
		if order.Snapshot.V.Payment.Kind == OnlineCheckout && order.PaymentStatus != "paid" {
			return catalog.Invalid("email", lang.Get(ctx, "Wait for online payment confirmation."))
		}
		return updateCommercialNotices(ctx, id, order.CommercialRevision, true)
	})
}

func updateCommercialNotices(ctx context.Context, id, revision int64, emailCustomer bool) error {
	if revision > 0 {
		prior := Receipts.WhereEq("order_id", id).WhereIn("kind", []string{ReceiptKind, mails.StaffOrder}).Where("revision", "<", revision)
		if err := supersedeNotices(ctx, prior); err != nil {
			return err
		}
	}
	if !emailCustomer {
		return nil
	}
	settings, err := LoadNotificationSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.OrderReceiptEnabled {
		return catalog.Invalid("email", lang.Get(ctx, "Enable the order summary in email settings."))
	}
	order, err := Orders.Find[Order](ctx, id)
	if err != nil {
		return err
	}
	snapshot := order.Snapshot.V
	payload, err := buildNotification(ctx, order, ReceiptKind, snapshot.CustomerLocale(settings.Locale), mail.Addr(snapshot.Email, snapshot.Name))
	if err != nil {
		return err
	}
	return enqueueNotice(ctx, order, ReceiptKind, "", order.ReceiptSequence(), payload)
}
