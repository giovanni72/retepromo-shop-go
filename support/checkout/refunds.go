package checkout

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/internal/shopmodules"
	"app/services"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/paymentgateways"
)

var PaymentRefunds = db.Table("shop_payment_refunds")

type OnlineRefund struct {
	ReturnRefundID   *int64     `json:"-"`
	AmountCents      int64      `json:"-"`
	AdminID          *int64     `json:"-"`
	InspectionID     *string    `json:"-"`
	ProviderRefundID *string    `json:"-"`
	LeaseToken       *string    `json:"-"`
	RequestedAt      *time.Time `json:"-"`
	Reference        string     `json:"-"`
	IntentID         string     `json:"-"`
	Reason           string     `json:"-"`
	Issue            string     `json:"-"`
	State            string     `json:"state"`
	ID               int64      `json:"-"`
	AttemptID        int64      `json:"-"`
	Failures         int        `json:"-"`
}

func LoadOnlineRefund(ctx context.Context, attempt *PaymentAttempt) (*OnlineRefund, error) {
	if attempt == nil {
		return nil, nil
	}
	item, err := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereNull("return_refund_id").First[OnlineRefund](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &item, err
}

func RequestOnlineRefund(ctx context.Context, orderID, revision, adminID int64, reason string) error {
	return paymentTransaction(ctx, operationlog.Transaction, func(ctx context.Context, confirm func(*db.Query)) error {
		operationlog.Observe(ctx, "refunds.request", orderID)
		order, err := Orders.LockForUpdate().Find[Order](ctx, orderID)
		if err != nil {
			return err
		}
		attempt, err := PaymentAttempts.WhereEq("order_id", orderID).LockForUpdate().First[PaymentAttempt](ctx)
		if err != nil {
			return err
		}
		busy, err := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereNotNull("return_refund_id").Where("state", "<>", "failed").Exists(ctx)
		if err != nil {
			return err
		}
		if busy {
			return returnError(ctx, "Already handled in after-sales support.")
		}
		query := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereNull("return_refund_id")
		existing, err := query.LockForUpdate().First[OnlineRefund](ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if existing.RequestedAt != nil || existing.State == paymentgateways.RefundSucceeded || order.PaymentStatus == StatusRefunded {
			return nil
		}
		if existing.ID != 0 && existing.State != paymentgateways.RefundFailed {
			return catalog.Invalid("reason", lang.Get(ctx, "Check the previously detected refund before requesting another one."))
		}
		if order.Status != "placed" || order.PaymentStatus != "paid" || !order.Unshipped() ||
			attempt.State != paymentgateways.Paid || attempt.IntentID == nil {
			return catalog.Invalid("reason", lang.Get(ctx, "Only paid online orders awaiting shipment can be refunded here."))
		}
		if revision != order.StatusRevision {
			return staleOrderStatus(ctx)
		}
		gateway := services.From(ctx).PaymentGateways[attempt.ProviderID]
		if gateway == nil || gateway.Scope() != attempt.ProviderScope {
			return catalog.Invalid("reason", lang.Get(ctx, "The original account or environment is disconnected. Check and refund through the original provider account."))
		}
		now := date.Now(ctx)
		confirm(PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereEq("intent_id", *attempt.IntentID).WhereEq("admin_id", adminID).WhereEq("reason", reason).WhereNotNull("requested_at"))
		values := db.Values{"admin_id": adminID, "reason": reason, "requested_at": now, "next_check_at": now, "state": "queued"}
		if existing.ID != 0 {
			if existing.IntentID != *attempt.IntentID && existing.ProviderRefundID != nil {
				return catalog.Invalid("reason", lang.Get(ctx, "The previous refund result needs verification."))
			}
			values["intent_id"] = *attempt.IntentID
			values["provider_refund_id"] = nil
			_, err = query.Update(ctx, values)
			return err
		}
		values["attempt_id"], values["intent_id"], values["reference"] = attempt.ID, *attempt.IntentID, "retepromo-refund-"+rand.Text()
		return PaymentRefunds.Insert(ctx, values)
	})
}

func runOnlineRefunds(ctx context.Context) error {
	var failures []error
	for range 6 {
		item, attempt, err := claimRefund(ctx, 0)
		if err != nil {
			return errors.Join(append(failures, err)...)
		}
		if item == nil {
			break
		}
		if err := reconcileRefund(ctx, *item, attempt); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func claimRefund(ctx context.Context, attemptID int64) (item *OnlineRefund, attempt PaymentAttempt, err error) {
	gateways := services.From(ctx).PaymentGateways
	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		active := PaymentAttempts.WhereEq("state", paymentgateways.Paid).WhereGroup(func(q *db.Query) *db.Query {
			for id, gateway := range gateways {
				q = q.OrWhereGroup(func(pair *db.Query) *db.Query {
					return pair.WhereEq("provider_id", id).WhereEq("provider_scope", gateway.Scope())
				})
			}
			return q
		}).Select("id")
		query := PaymentRefunds.WhereIn("attempt_id", active).Where("next_check_at", "<=", now).
			WhereIn("state", []string{"queued", paymentgateways.RefundPending}).
			WhereGroup(func(q *db.Query) *db.Query {
				return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
			}).OrderBy("next_check_at").OrderBy("id").SkipLocked()
		if attemptID != 0 {
			query = query.WhereEq("attempt_id", attemptID)
		}
		found, err := query.First[OnlineRefund](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		attempt, err = PaymentAttempts.Find[PaymentAttempt](ctx, found.AttemptID)
		if err != nil {
			return err
		}
		token := rand.Text()
		found.LeaseToken = &token
		item = &found
		_, err = PaymentRefunds.WhereEq("id", item.ID).Update(ctx, db.Values{"lease_token": token, "lease_until": now.Add(time.Minute)})
		return err
	})
	return
}

var errRefundLeaseLost = errors.New("refund lease lost")

func reconcileRefund(ctx context.Context, item OnlineRefund, attempt PaymentAttempt) error {
	gateway := services.From(ctx).PaymentGateways[attempt.ProviderID]
	if gateway == nil || gateway.Scope() != attempt.ProviderScope {
		return deferRefund(ctx, item, "provider-unavailable", false)
	}
	if attempt.IntentID == nil || *attempt.IntentID != item.IntentID {
		return deferRefund(ctx, item, "payment-data-mismatch", true)
	}
	result, issue, err := fetchRefund(ctx, gateway, item, attempt)
	if errors.Is(err, errRefundLeaseLost) {
		return nil
	}
	if err != nil {
		return errors.Join(err, deferRefund(ctx, item, "gateway-unavailable", false))
	}
	if issue != "" {
		return deferRefund(ctx, item, issue, issue != "refund-not-visible" || item.Failures >= 4)
	}
	if err := applyRefundResult(ctx, item, attempt, result); err != nil {
		return errors.Join(err, deferRefund(ctx, item, "refund-not-applied", false))
	}
	return nil
}

func fetchRefund(ctx context.Context, gateway paymentgateways.Gateway, item OnlineRefund, attempt PaymentAttempt) (paymentgateways.Refund, string, error) {
	if item.ProviderRefundID != nil {
		result, err := gateway.InspectRefund(ctx, *item.ProviderRefundID)
		return result, "", err
	}
	// A staff-entered ID is only a lookup candidate until the provider confirms the payment and amount.
	if item.InspectionID != nil {
		result, err := gateway.InspectRefund(ctx, *item.InspectionID)
		if err != nil || result.ID != *item.InspectionID {
			return paymentgateways.Refund{}, "refund-lookup-failed", nil
		}
		return result, "", nil
	}
	var result paymentgateways.Refund
	var issue string
	var err error
	if item.ReturnRefundID != nil {
		result, issue, err = returnProviderHistory(ctx, gateway, item, attempt)
	} else {
		result, issue, err = findRefundInHistory(ctx, gateway, item.IntentID, attempt)
	}
	if err != nil || issue != "" {
		return result, issue, err
	}
	if result.ID != "" && (item.ReturnRefundID != nil || result.State != paymentgateways.RefundFailed || item.RequestedAt == nil) {
		return result, "", nil
	}
	if item.RequestedAt == nil {
		return paymentgateways.Refund{}, "refund-not-visible", nil
	}
	claim := PaymentRefunds.WhereEq("id", item.ID).WhereEq("lease_token", *item.LeaseToken).
		WhereIn("state", []string{"queued", paymentgateways.RefundPending}).
		WhereNull("provider_refund_id").WhereEq("intent_id", item.IntentID).WhereEq("reference", item.Reference).
		WhereEq("requested_at", *item.RequestedAt)
	renewed, err := renewPaymentLease(ctx, claim)
	if err != nil {
		return paymentgateways.Refund{}, "", err
	}
	if !renewed {
		return paymentgateways.Refund{}, "", errRefundLeaseLost
	}
	window := 23 * time.Hour
	if attempt.ProviderID == shopmodules.PayPal {
		window = 2 * time.Hour
	}
	if !date.Now(ctx).Before(item.RequestedAt.Add(window)) {
		return paymentgateways.Refund{}, "refund-retry-window", nil
	}
	result, err = gateway.CreateRefund(ctx, item.IntentID, refundCents(item, attempt), attempt.Currency, item.Reference)
	return result, "", err
}

func findRefundInHistory(ctx context.Context, gateway paymentgateways.Gateway, intent string, attempt PaymentAttempt) (paymentgateways.Refund, string, error) {
	list, err := gateway.ListRefunds(ctx, intent)
	if err != nil {
		return paymentgateways.Refund{}, "", err
	}
	if list.More {
		return paymentgateways.Refund{}, "ambiguous-refund-history", nil
	}
	var active, failed paymentgateways.Refund
	for _, entry := range list.Items {
		if entry.ID == "" || entry.IntentID != intent || entry.Currency != attempt.Currency {
			return paymentgateways.Refund{}, "refund-data-mismatch", nil
		}
		if entry.State == paymentgateways.RefundFailed {
			if entry.Cents == attempt.AmountCents {
				failed = entry
			}
			continue
		}
		if entry.Cents != attempt.AmountCents || active.ID != "" {
			return paymentgateways.Refund{}, "partial-or-ambiguous-refund", nil
		}
		active = entry
	}
	if active.ID != "" {
		return active, "", nil
	}
	return failed, "", nil
}

func deferRefund(ctx context.Context, item OnlineRefund, issue string, review bool) error {
	values := db.Values{"lease_token": nil, "lease_until": nil, "issue": issue,
		"failures": db.Raw("failures + 1"), "next_check_at": date.Now(ctx).Add(time.Duration(1<<min(item.Failures, 5)) * time.Minute)}
	if item.ReturnRefundID != nil && item.Failures >= 4 {
		review = true
	}
	if review {
		values["state"], values["next_check_at"] = "review", nil
	}
	if review && item.ReturnRefundID != nil {
		return db.Transaction(ctx, func(ctx context.Context) error {
			orderID, err := PaymentAttempts.WhereEq("id", item.AttemptID).Value[int64](ctx, "order_id")
			if err != nil {
				return err
			}
			o, err := Orders.LockForUpdate().Find[Order](ctx, orderID)
			if err != nil {
				return err
			}
			n, err := PaymentRefunds.WhereEq("id", item.ID).WhereEq("lease_token", *item.LeaseToken).Update(ctx, values)
			if err != nil || n == 0 {
				return err
			}
			return applyReturnOutcome(ctx, o, item, "review")
		})
	}
	_, err := PaymentRefunds.WhereEq("id", item.ID).WhereEq("lease_token", *item.LeaseToken).Update(ctx, values)
	return err
}

func applyRefundResult(ctx context.Context, claim OnlineRefund, attempt PaymentAttempt, result paymentgateways.Refund) error {
	return paymentTransaction(ctx, operationlog.Transaction, func(ctx context.Context, confirm func(*db.Query)) error {
		operationlog.Observe(ctx, "refunds.apply", attempt.OrderID)
		order, err := Orders.LockForUpdate().Find[Order](ctx, attempt.OrderID)
		if err != nil {
			return err
		}
		item, err := PaymentRefunds.LockForUpdate().Find[OnlineRefund](ctx, claim.ID)
		if err != nil {
			return err
		}
		if item.LeaseToken == nil || *item.LeaseToken != *claim.LeaseToken {
			return nil
		}
		if item.ReturnRefundID == nil && result.State == "succeeded" {
			exists, err := ReturnRefunds.WhereEq("order_id", order.ID).Where("state", "<>", "failed").Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				return deferRefund(ctx, item, "unexpected-full-refund", true)
			}
		}
		if item.ReturnRefundID != nil {
			known, err := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereEq("provider_refund_id", result.ID).Where("id", "<>", item.ID).Exists(ctx)
			if err != nil {
				return err
			}
			if known {
				return deferRefund(ctx, item, "duplicate-provider-refund", true)
			}
		}
		if issue := refundResultIssue(order, item, attempt, result); issue != "" {
			return deferRefund(ctx, item, issue, true)
		}
		confirm(PaymentRefunds.WhereEq("id", item.ID).WhereEq("attempt_id", attempt.ID).WhereEq("reference", item.Reference).WhereEq("provider_refund_id", result.ID).WhereEq("state", result.State).WhereNull("lease_token"))
		return saveRefundResult(ctx, order, item, result)
	})
}

func refundResultIssue(order Order, item OnlineRefund, attempt PaymentAttempt, result paymentgateways.Refund) string {
	if result.ID == "" || (item.ProviderRefundID != nil && *item.ProviderRefundID != result.ID) ||
		result.IntentID != item.IntentID || result.Cents != refundCents(item, attempt) || (result.Reference != "" && item.ReturnRefundID != nil && result.Reference != item.Reference) || result.Currency != attempt.Currency ||
		order.PaymentStatus != "paid" || order.GrossCents != attempt.AmountCents || order.Snapshot.V.Payment.ProviderID != attempt.ProviderID ||
		order.Snapshot.V.Payment.ProviderScope != attempt.ProviderScope {
		return "refund-data-mismatch"
	}
	switch result.State {
	case paymentgateways.RefundPending, paymentgateways.RefundSucceeded, paymentgateways.RefundFailed:
		return ""
	default:
		return "unexpected-refund-state"
	}
}

func saveRefundResult(ctx context.Context, order Order, item OnlineRefund, result paymentgateways.Refund) error {
	values := db.Values{"provider_refund_id": result.ID, "inspection_id": nil, "state": result.State, "issue": "", "failures": 0,
		"lease_token": nil, "lease_until": nil, "next_check_at": nil}
	switch result.State {
	case paymentgateways.RefundPending:
		values["next_check_at"] = date.Now(ctx).Add(time.Minute)
	case paymentgateways.RefundSucceeded:
		if item.ReturnRefundID == nil {
			if err := settleRefund(ctx, order, item.AdminID, item.Reason, false); err != nil {
				return err
			}
		}
	case paymentgateways.RefundFailed:
		values["issue"] = "provider-rejected-refund"
	}
	_, err := PaymentRefunds.WhereEq("id", item.ID).Update(ctx, values)
	if err == nil && item.ReturnRefundID != nil {
		return applyReturnOutcome(ctx, order, item, result.State)
	}
	return err
}

func settleRefund(ctx context.Context, order Order, adminID *int64, reason string, afterSale bool) error {
	now := date.Now(ctx)
	fields := db.Values{"payment_status": StatusRefunded, "refunded_at": now}
	note := "Rimborso integrale confermato dal provider."
	if afterSale {
		note = "Rimborso integrale confermato nel post-vendita."
	}
	if reason != "" {
		note += "\n" + reason
	}
	var target *OrderStatus
	if order.Unshipped() {
		skipped, err := restoreStock(ctx, order, stockRefunded)
		if err != nil {
			return err
		}
		fields["status"], fields["cancelled_at"] = "cancelled", now
		status, err := statusForRole(ctx, StatusRefunded)
		if err != nil {
			return err
		}
		target = &status
		if len(skipped) > 0 {
			note += "\nGiacenza non ripristinata per articoli rimossi: " + strings.Join(skipped, ", ")
		}
	}
	if err := writeOrderTransition(ctx, order, fields, target, adminID); err != nil {
		return err
	}
	if !afterSale {
		if err := queueOutcomeNotice(ctx, order, StatusRefunded); err != nil {
			return err
		}
	}
	return Events.Insert(ctx, db.Values{"order_id": order.ID, "action": "refund", "note": note, "created_at": now, "admin_id": adminID})
}

func rememberRefundEvent(ctx context.Context, attempt PaymentAttempt, intent string) error {
	now := date.Now(ctx)
	query := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereNull("return_refund_id")
	current, err := query.LockForUpdate().First[OnlineRefund](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return PaymentRefunds.Insert(ctx, db.Values{"attempt_id": attempt.ID, "intent_id": intent, "reference": "retepromo-refund-" + rand.Text(), "next_check_at": now})
	}
	if err != nil || current.State == paymentgateways.RefundSucceeded || current.Issue == "capture-reversed" {
		return err
	}
	values := db.Values{"next_check_at": now}
	if current.IntentID != intent {
		if attempt.IntentID == nil || *attempt.IntentID != intent || current.RequestedAt != nil || current.ProviderRefundID != nil {
			return nil
		}
		values["intent_id"], values["state"] = intent, "queued"
	}
	if current.State == paymentgateways.RefundFailed {
		// A notification for a failed refund may arrive after the provider's idempotency window.
		_, err := PaymentAttempts.WhereEq("id", attempt.ID).Update(ctx, db.Values{"next_check_at": now})
		return err
	}
	if current.State == "review" {
		values["state"] = "queued"
	}
	_, err = query.Update(ctx, values)
	return err
}
