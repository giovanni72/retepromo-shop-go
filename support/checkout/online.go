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
	"go.laravel.com/mail"

	"app/internal/shopmodules"
	texts "app/resources/translations"
	"app/services"
	"app/support/catalog"
	"app/support/coupons"
	"app/support/operationlog"
	"app/support/paymentgateways"
	"app/support/shoplocale"
	"app/support/storefront"
)

var PaymentAttempts = db.Table("shop_payment_attempts")
var PaymentEvents = db.Table("shop_payment_events")

type PaymentAttempt struct {
	CaptureRequestedAt *time.Time `json:"-"`
	PendingCaptureID   *string    `json:"-"`
	StartedAt          *time.Time `json:"-"`
	CancelRequestedAt  *time.Time `json:"cancel_requested_at"`
	CancelAdminID      *int64     `json:"-"`
	CancelReason       string     `json:"-"`
	SessionID          *string    `json:"-"`
	IntentID           *string    `json:"-"`
	LeaseToken         *string    `json:"-"`
	LeaseUntil         *time.Time `json:"-"`
	NextCheckAt        *time.Time `json:"-"`
	Reference          string     `json:"-"`
	HostedURL          string     `json:"-"`
	ReturnURL          string     `json:"-"`
	Label              string     `json:"-"`
	Currency           string     `json:"-"`
	CheckoutLocale     string     `json:"-"`
	ProviderID         string     `json:"provider_id"`
	ProviderScope      string     `json:"-"`
	Presentation       string     `json:"-"`
	State              string     `json:"state"`
	Issue              string     `json:"-"`
	ID                 int64      `json:"-"`
	OrderID            int64      `json:"-"`
	AmountCents        int64      `json:"-"`
	Failures           int        `json:"-"`
	ExpiresAt          time.Time  `json:"expires_at"`
}

func OnlineAttempt(ctx context.Context, orderID int64) (*PaymentAttempt, error) {
	item, err := PaymentAttempts.WhereEq("order_id", orderID).First[PaymentAttempt](ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &item, err
}

func OnlineGateway(ctx context.Context, provider string) paymentgateways.Gateway {
	gateway := services.From(ctx).CheckoutGateway(ctx, provider)
	if gateway == nil || !gateway.AllowsReturnURL(storefront.Origin(ctx)) {
		return nil
	}
	return gateway
}

func reserveOnlinePayment(ctx context.Context, order Order, guest bool) error {
	snapshot := order.Snapshot.V
	gateway := OnlineGateway(ctx, snapshot.Payment.ProviderID)
	origin := storefront.Origin(ctx)
	if gateway == nil || gateway.Scope() != snapshot.Payment.ProviderScope ||
		!gateway.Allows(snapshot.Currency, snapshot.Totals.Gross) {
		return catalog.Invalid("review", texts.Get(ctx, "The online payment method is unavailable. Refresh the quote."))
	}
	path := "/account/orders/"
	if guest {
		path = "/checkout/receipt/"
	}
	label := "Ordine"
	if snapshot.Locale == "en" {
		label = "Order"
	}
	now := date.Now(ctx)
	presentation := paymentgateways.HostedPresentation
	if elements, ok := gateway.(paymentgateways.ElementsGateway); ok && paymentgateways.ValidElementsKey(elements.ElementsKey()) {
		presentation = paymentgateways.ElementsPresentation
	}
	// An existing attempt must keep the original provider parameters on retries.
	var checkoutLocale string
	if localized, ok := gateway.(paymentgateways.CheckoutLocaleSupport); ok && localized.SupportsCheckoutLocale() {
		code := snapshot.CustomerLocale("it")
		checkoutLocale = paymentgateways.ProviderLocale(gateway, code, shoplocale.For(ctx).Definitions()[code].Fallback)
	}
	return PaymentAttempts.Insert(ctx, db.Values{"order_id": order.ID, "provider_id": snapshot.Payment.ProviderID, "provider_scope": gateway.Scope(),
		"reference": "retepromo-" + rand.Text(), "return_url": origin + shoplocale.For(ctx).Path(snapshot.Locale, path+order.Reference), "label": label + " " + order.Reference,
		"currency": snapshot.Currency, "amount_cents": snapshot.Totals.Gross, "presentation": presentation, "checkout_locale": checkoutLocale,
		"created_at": now, "next_check_at": now, "expires_at": now.Add(2 * time.Hour)})
}

func RunOnlinePayments(ctx context.Context) error {
	if len(services.From(ctx).PaymentGateways) == 0 {
		return nil
	}
	return errors.Join(runPaymentChecks(ctx, false), runOnlineRefunds(ctx), runPaymentChecks(ctx, true))
}

func runPaymentChecks(ctx context.Context, paid bool) error {
	var result []error
	for range 6 {
		attempt, err := claimPayment(ctx, 0, paid)
		if err != nil {
			return errors.Join(append(result, err)...)
		}
		if attempt == nil {
			break
		}
		if err := reconcilePayment(ctx, *attempt); err != nil {
			result = append(result, err)
		}
	}
	return errors.Join(result...)
}

func ProgressOnlinePayment(ctx context.Context, orderID int64) (*PaymentAttempt, error) {
	if err := progressPayment(ctx, orderID, false); err != nil {
		return nil, err
	}
	return OnlineAttempt(ctx, orderID)
}

func progressPayment(ctx context.Context, orderID int64, paid bool) error {
	attempt, err := claimPayment(ctx, orderID, paid)
	if err != nil || attempt == nil {
		return err
	}
	return reconcilePayment(ctx, *attempt)
}

func RecheckOnlinePayment(ctx context.Context, orderID int64) error {
	var refundAttemptID int64
	var checkPaid bool
	err := operationlog.Transaction(ctx, func(ctx context.Context) error {
		item, err := PaymentAttempts.WhereEq("order_id", orderID).LockForUpdate().First[PaymentAttempt](ctx)
		if err != nil {
			return err
		}
		gateway := services.From(ctx).PaymentGateways[item.ProviderID]
		if gateway == nil || gateway.Scope() != item.ProviderScope {
			return catalog.Invalid("payment", lang.Get(ctx, "The original provider for this payment attempt is unavailable."))
		}
		if item.State == paymentgateways.Expired {
			return nil
		}
		now := date.Now(ctx)
		if item.State == paymentgateways.Paid {
			managed, err := PaymentRefunds.WhereEq("attempt_id", item.ID).WhereNotNull("return_refund_id").Where("state", "<>", "failed").Exists(ctx)
			if err != nil {
				return err
			}
			if managed {
				return returnError(ctx, "Check the refund in the return case.")
			}
			query := PaymentRefunds.WhereEq("attempt_id", item.ID).WhereNull("return_refund_id")
			refund, err := query.LockForUpdate().First[OnlineRefund](ctx)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if refund.Issue == "capture-reversed" {
				return catalog.Invalid("payment", lang.Get(ctx, "PayPal reversed the payment. Check the transaction in the store account."))
			}
			if refund.State == paymentgateways.RefundSucceeded {
				return nil
			}
			if refund.ID == 0 || refund.State == paymentgateways.RefundFailed {
				checkPaid = true
				_, err = PaymentAttempts.WhereEq("id", item.ID).Update(ctx, db.Values{"next_check_at": now})
				return err
			}
			refundAttemptID = item.ID
			_, err = query.Update(ctx, db.Values{"state": "queued", "next_check_at": now})
			return err
		}
		if item.SessionID == nil && !now.Add(35*time.Minute).Before(item.ExpiresAt) {
			return catalog.Invalid("payment", lang.Get(ctx, "The session was not confirmed. Look up the reference in the provider dashboard."))
		}
		values := db.Values{"next_check_at": now}
		if item.State == "review" {
			values["state"] = paymentgateways.Processing
		}
		_, err = PaymentAttempts.WhereEq("id", item.ID).Update(ctx, values)
		return err
	})
	if err != nil {
		return err
	}
	if refundAttemptID != 0 {
		refund, attempt, err := claimRefund(ctx, refundAttemptID)
		if err != nil || refund == nil {
			return err
		}
		return reconcileRefund(ctx, *refund, attempt)
	}
	return progressPayment(ctx, orderID, checkPaid)
}

func RequestOnlineCancellation(ctx context.Context, orderID, revision, adminID int64, reason string) error {
	return paymentTransaction(ctx, operationlog.Transaction, func(ctx context.Context, confirm func(*db.Query)) error {
		order, err := Orders.LockForUpdate().Find[Order](ctx, orderID)
		if err != nil {
			return err
		}
		item, err := PaymentAttempts.WhereEq("order_id", orderID).LockForUpdate().First[PaymentAttempt](ctx)
		if err != nil {
			return err
		}
		if item.CancelRequestedAt != nil || item.State == paymentgateways.Expired {
			return nil
		}
		if order.Status != "placed" || order.PaymentStatus != "pending" || !order.Unshipped() {
			return catalog.Invalid("reason", lang.Get(ctx, "The order must still be unpaid and unshipped."))
		}
		if revision != order.StatusRevision {
			return staleOrderStatus(ctx)
		}
		now := date.Now(ctx)
		item.CancelRequestedAt, item.CancelReason, item.CancelAdminID = &now, reason, &adminID
		fields := db.Values{"cancel_requested_at": now, "cancel_reason": reason, "cancel_admin_id": adminID, "hosted_url": ""}
		if item.StartedAt == nil && item.SessionID == nil {
			if err := expireOnlineOrder(ctx, order, item); err != nil {
				return err
			}
			fields["state"], fields["next_check_at"] = paymentgateways.Expired, nil
		} else {
			gateway := services.From(ctx).PaymentGateways[item.ProviderID]
			if gateway == nil || gateway.Scope() != item.ProviderScope {
				return catalog.Invalid("reason", lang.Get(ctx, "The original provider is unavailable."))
			}
			if item.SessionID == nil && !now.Add(35*time.Minute).Before(item.ExpiresAt) {
				return catalog.Invalid("reason", lang.Get(ctx, "Verify that the provider has closed the session."))
			}
			fields["next_check_at"] = now
			if item.State == "review" {
				fields["state"] = paymentgateways.Processing
			}
		}
		confirm(PaymentAttempts.WhereEq("id", item.ID).WhereEq("order_id", orderID).WhereEq("cancel_admin_id", adminID).WhereEq("cancel_reason", reason).WhereNotNull("cancel_requested_at"))
		_, err = PaymentAttempts.WhereEq("id", item.ID).Update(ctx, fields)
		return err
	})
}

func claimPayment(ctx context.Context, orderID int64, paid bool) (*PaymentAttempt, error) {
	gateways := services.From(ctx).PaymentGateways
	if len(gateways) == 0 {
		return nil, nil
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (*PaymentAttempt, error) {
		now := date.Now(ctx)
		query := PaymentAttempts.Where("next_check_at", "<=", now).
			WhereGroup(func(q *db.Query) *db.Query {
				return q.WhereNull("lease_until").OrWhere("lease_until", "<=", now)
			}).WhereGroup(func(q *db.Query) *db.Query {
			for id, gateway := range gateways {
				q = q.OrWhereGroup(func(pair *db.Query) *db.Query {
					return pair.WhereEq("provider_id", id).WhereEq("provider_scope", gateway.Scope())
				})
			}
			return q
		}).OrderBy("next_check_at").OrderBy("id").SkipLocked()
		if paid {
			query = query.WhereEq("state", paymentgateways.Paid).WhereNotNull("intent_id").
				WhereNotExists(PaymentRefunds.WhereColumn("attempt_id", "=", "shop_payment_attempts.id").
					Where("state", "<>", paymentgateways.RefundFailed))
		} else {
			query = query.WhereIn("state", []string{"creating", paymentgateways.Open, paymentgateways.Processing})
		}
		if orderID != 0 {
			query = query.WhereEq("order_id", orderID)
		}
		item, err := query.First[PaymentAttempt](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		token := rand.Text()
		item.LeaseToken = &token
		lease := db.Values{"lease_token": token, "lease_until": now.Add(time.Minute)}
		if !paid {
			lease["started_at"] = db.Raw("coalesce(started_at, ?)", now)
		}
		_, err = PaymentAttempts.WhereEq("id", item.ID).Update(ctx, lease)
		return &item, err
	})
}

// A provider lookup can outlast the claim. Skip contested rows and measure
// the remaining lease only after acquiring the lock, then check it again after commit.
func renewPaymentLease(ctx context.Context, claim *db.Query) (bool, error) {
	until, err := db.TransactionValue(ctx, func(ctx context.Context) (time.Time, error) {
		current, err := claim.WhereNotNull("lease_until").SkipLocked().Value[time.Time](ctx, "lease_until")
		if errors.Is(err, sql.ErrNoRows) {
			return time.Time{}, nil
		}
		if err != nil {
			return time.Time{}, err
		}
		now := date.Now(ctx)
		if !now.Before(current) {
			return time.Time{}, nil
		}
		next := now.Add(time.Minute)
		changed, err := claim.Update(ctx, db.Values{"lease_until": next})
		if err != nil || changed != 1 {
			return time.Time{}, err
		}
		return next, nil
	})
	return err == nil && date.Now(ctx).Before(until), err
}

func reconcilePayment(ctx context.Context, item PaymentAttempt) error {
	gateway := services.From(ctx).PaymentGateways[item.ProviderID]
	if item.State == paymentgateways.Paid {
		return reconcilePaidRefundHistory(ctx, item, gateway)
	}
	if gateway == nil || gateway.Scope() != item.ProviderScope {
		return deferPayment(ctx, item, "provider-unavailable", false)
	}
	var result paymentgateways.Session
	var err error
	if item.SessionID == nil {
		// Expiring requests are fixed across retries and never reused beyond the provider's idempotency window.
		if !date.Now(ctx).Add(35 * time.Minute).Before(item.ExpiresAt) {
			return deferPayment(ctx, item, "session-unconfirmed", true)
		}
		charge := paymentgateways.Charge{Reference: item.Reference, ReturnURL: item.ReturnURL, Label: item.Label,
			Currency: item.Currency, Cents: item.AmountCents, ExpiresAt: item.ExpiresAt, Locale: item.CheckoutLocale}
		if item.ProviderID == shopmodules.PayPal {
			order, e := Orders.Find[Order](db.Writer(ctx), item.OrderID)
			if e != nil {
				return errors.Join(e, deferPayment(ctx, item, "order-unavailable", false))
			}
			if requiresShippingAddress(order.Snapshot.V.Shipping.Kind) {
				a := order.Snapshot.V.Address
				charge.Shipping = &paymentgateways.ShippingAddress{Street: a["shipping_street"], Number: a["shipping_number"], City: a["shipping_city"], Region: a["shipping_region"], Country: a["shipping_country"], Postal: a["shipping_postal"], FirstName: a["recipient_first_name"], LastName: a["recipient_last_name"]}
			}
		}
		if item.Presentation == paymentgateways.ElementsPresentation {
			order, loadErr := Orders.Find[Order](db.Writer(ctx), item.OrderID)
			if loadErr != nil {
				return errors.Join(loadErr, deferPayment(ctx, item, "order-unavailable", false))
			}
			charge.Presentation, charge.Email = item.Presentation, order.Snapshot.V.Email
		}
		result, err = gateway.Create(ctx, charge)
	} else {
		result, err = gateway.Inspect(ctx, *item.SessionID)
	}
	if err != nil {
		return errors.Join(err, deferPayment(ctx, item, "gateway-unavailable", false))
	}
	if item.ProviderID == shopmodules.PayPal {
		return reconcileCapture(ctx, item, gateway, result)
	}
	if item.CancelRequestedAt != nil && result.State == paymentgateways.Open && matchesPayment(item, result) {
		claim := PaymentAttempts.WhereEq("id", item.ID).WhereEq("lease_token", *item.LeaseToken).
			WhereNotNull("cancel_requested_at").
			WhereIn("state", []string{"creating", paymentgateways.Open, paymentgateways.Processing}).
			WhereGroup(func(q *db.Query) *db.Query { return q.WhereNull("session_id").OrWhereEq("session_id", result.ID) })
		if renewed, err := renewPaymentLease(ctx, claim); err != nil || !renewed {
			return err
		}
		result, err = gateway.Expire(ctx, result.ID, item.Reference)
		if err != nil {
			return errors.Join(err, deferPayment(ctx, item, "expiration-unconfirmed", false))
		}
	}
	err = applyPaymentResult(ctx, item, result)
	if err != nil {
		return errors.Join(err, deferPayment(ctx, item, "outcome-not-applied", false))
	}
	return nil
}

func matchesPayment(item PaymentAttempt, result paymentgateways.Session) bool {
	presentation := result.Presentation
	if presentation == "" {
		presentation = paymentgateways.HostedPresentation
	}
	return result.ID != "" && (item.SessionID == nil || *item.SessionID == result.ID) &&
		result.Reference == item.Reference && result.Cents == item.AmountCents && result.Currency == item.Currency &&
		presentation == item.Presentation
}

func deferPayment(ctx context.Context, item PaymentAttempt, issue string, review bool) error {
	values := db.Values{"lease_token": nil, "lease_until": nil, "issue": issue,
		"failures": db.Raw("failures + 1"), "next_check_at": date.Now(ctx).Add(time.Duration(1<<min(item.Failures, 5)) * time.Minute)}
	if review {
		values["state"], values["next_check_at"], values["hosted_url"] = "review", nil, ""
	}
	_, err := PaymentAttempts.WhereEq("id", item.ID).WhereEq("lease_token", *item.LeaseToken).Update(ctx, values)
	return err
}

func applyPaymentResult(ctx context.Context, claim PaymentAttempt, result paymentgateways.Session) error {
	return paymentTransaction(ctx, operationlog.Transaction, func(ctx context.Context, confirm func(*db.Query)) error {
		operationlog.Observe(ctx, "payments.apply", claim.OrderID)
		order, err := Orders.LockForUpdate().Find[Order](ctx, claim.OrderID)
		if err != nil {
			return err
		}
		item, err := PaymentAttempts.LockForUpdate().Find[PaymentAttempt](ctx, claim.ID)
		if err != nil {
			return err
		}
		if item.LeaseToken == nil || *item.LeaseToken != *claim.LeaseToken {
			return nil
		}
		if issue := paymentResultIssue(order, item, result); issue != "" {
			return deferPayment(ctx, item, issue, true)
		}
		proof := PaymentAttempts.WhereEq("id", item.ID).WhereEq("order_id", order.ID).
			WhereEq("provider_id", item.ProviderID).WhereEq("provider_scope", item.ProviderScope).
			WhereEq("reference", item.Reference).WhereEq("session_id", result.ID).WhereEq("state", result.State).WhereNull("lease_token")
		if result.State == paymentgateways.Paid {
			proof = proof.WhereEq("intent_id", result.Intent)
		}
		confirm(proof)
		return savePaymentResult(ctx, order, item, result, claim.CancelRequestedAt != nil)
	})
}

func paymentResultIssue(order Order, item PaymentAttempt, result paymentgateways.Session) string {
	if !matchesPayment(item, result) ||
		order.Status != "placed" || order.PaymentStatus != "pending" || order.GrossCents != item.AmountCents ||
		order.Snapshot.V.Payment.ProviderID != item.ProviderID || order.Snapshot.V.Payment.ProviderScope != item.ProviderScope {
		return "payment-data-mismatch"
	}
	switch result.State {
	case paymentgateways.Open, paymentgateways.Processing:
		if result.URL != "" && (item.Presentation == paymentgateways.ElementsPresentation || !paymentgateways.ValidHostedURL(result.URL)) {
			return "invalid-payment-url"
		}
	case paymentgateways.Paid:
		if result.Intent == "" {
			return "missing-payment-intent"
		}
	case paymentgateways.Expired:
	default:
		return "unexpected-payment-state"
	}
	return ""
}

func savePaymentResult(ctx context.Context, order Order, item PaymentAttempt, result paymentgateways.Session, cancellationChecked bool) error {
	now := date.Now(ctx)
	values := db.Values{"session_id": result.ID, "state": result.State, "hosted_url": "", "issue": "",
		"lease_token": nil, "lease_until": nil, "failures": 0, "next_check_at": nil}
	if item.ProviderID == shopmodules.PayPal && result.Intent != "" {
		values["pending_capture_id"] = result.Intent
	}
	switch result.State {
	case paymentgateways.Open, paymentgateways.Processing:
		values["next_check_at"] = now.Add(time.Minute)
		if item.CancelRequestedAt == nil {
			values["hosted_url"] = result.URL
		} else if !cancellationChecked && result.State == paymentgateways.Open {
			values["next_check_at"] = now
		}
	case paymentgateways.Paid:
		values["intent_id"] = result.Intent
		values["next_check_at"] = now.Add(paidRefundCheckInterval)
		if item.CancelRequestedAt != nil {
			values["issue"] = "paid-before-expiry"
		}
		if err := settleOnlinePayment(ctx, order); err != nil {
			return err
		}
	case paymentgateways.Expired:
		if err := expireOnlineOrder(ctx, order, item); err != nil {
			return err
		}
	}
	_, err := PaymentAttempts.WhereEq("id", item.ID).Update(ctx, values)
	return err
}

func settlePayment(ctx context.Context, order Order, adminID *int64) error {
	now := date.Now(ctx)
	fields := db.Values{"payment_status": "paid", "paid_at": now}
	status, err := OrderStatuses.SharedLock().Find[OrderStatus](ctx, order.DisplayStatusID)
	if err != nil {
		return err
	}
	var next *OrderStatus
	if order.Unshipped() && status.Role == StatusAwaiting {
		preparing, err := statusForRole(ctx, StatusPreparing)
		if err != nil {
			return err
		}
		next, fields["fulfillment_status"] = &preparing, StatusPreparing
	}
	if err := writeOrderTransition(ctx, order, fields, next, adminID); err != nil {
		return err
	}
	return reconsiderCancellation(ctx, order)
}

func settleOnlinePayment(ctx context.Context, order Order) error {
	if err := settlePayment(ctx, order, nil); err != nil {
		return err
	}
	now := date.Now(ctx)
	if err := Events.Insert(ctx, db.Values{"order_id": order.ID, "action": RecordPayment, "note": "Pagamento online riconciliato.", "created_at": now}); err != nil {
		return err
	}
	settings, err := LoadNotificationSettings(ctx)
	if err != nil || (!settings.OrderReceiptEnabled && !settings.Payment) {
		return err
	}
	order.PaymentStatus = "paid"
	snapshot := order.Snapshot.V
	payload, err := buildNotification(ctx, order, ReceiptKind, snapshot.CustomerLocale(settings.Locale), mail.Addr(snapshot.Email, snapshot.Name))
	if err != nil {
		return err
	}
	return enqueueNotice(ctx, order, ReceiptKind, "", 0, payload)
}

func expireOnlineOrder(ctx context.Context, order Order, attempt PaymentAttempt) error {
	skipped, err := restoreStock(ctx, order, stockExpired)
	if err != nil {
		return err
	}
	target, err := statusForRole(ctx, StatusCancelled)
	if err != nil {
		return err
	}
	now := date.Now(ctx)
	if err := writeOrderTransition(ctx, order, db.Values{"status": "cancelled", "cancelled_at": now}, &target, attempt.CancelAdminID); err != nil {
		return err
	}
	if _, err := coupons.Uses.WhereEq("order_id", order.ID).Delete(ctx); err != nil {
		return err
	}
	note := "Sessione di pagamento scaduta."
	if attempt.CancelReason != "" {
		note = attempt.CancelReason
	}
	if len(skipped) > 0 {
		note += "\nGiacenza non ripristinata per articoli rimossi: " + strings.Join(skipped, ", ")
	}
	if err := queueOutcomeNotice(ctx, order, StatusCancelled); err != nil {
		return err
	}
	return Events.Insert(ctx, db.Values{"order_id": order.ID, "action": CancelOrder, "note": note, "created_at": now, "admin_id": attempt.CancelAdminID})
}

var ErrPaymentNotReady = errors.New("payment not yet available")

func RememberPaymentEvent(ctx context.Context, provider, scope string, event paymentgateways.Event) error {
	return paymentTransaction(ctx, db.Transaction, func(ctx context.Context, confirm func(*db.Query)) error {
		query := PaymentAttempts.WhereEq("provider_id", provider).WhereEq("provider_scope", scope)
		if event.Reference != "" {
			query = query.WhereEq("reference", event.Reference)
		} else if event.IntentID != "" {
			query = query.WhereEq("intent_id", event.IntentID)
		} else {
			query = query.WhereEq("session_id", event.SessionID)
		}
		item, err := query.LockForUpdate().First[PaymentAttempt](ctx)
		if errors.Is(err, sql.ErrNoRows) && provider == shopmodules.PayPal {
			return ErrPaymentNotReady
		}
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if event.SessionID != "" && item.SessionID != nil && *item.SessionID != event.SessionID {
			return nil
		}
		if event.IntentID != "" && item.IntentID != nil && *item.IntentID != event.IntentID {
			return nil
		}
		now := date.Now(ctx)
		confirm(PaymentEvents.WhereEq("provider_id", provider).WhereEq("provider_scope", scope).WhereEq("event_id", event.ID).WhereEq("attempt_id", item.ID))
		inserted, err := PaymentEvents.InsertOrIgnore(ctx, db.Values{"attempt_id": item.ID, "provider_id": provider,
			"provider_scope": scope, "event_id": event.ID, "created_at": now})
		if err != nil || inserted == 0 {
			return err
		}
		if event.IntentID != "" {
			if item.State == paymentgateways.Expired {
				return nil
			}
			if event.Reversal {
				active, err := PaymentRefunds.WhereEq("attempt_id", item.ID).WhereNotNull("return_refund_id").WhereIn("state", []string{"queued", "pending"}).LockForUpdate().Get[OnlineRefund](ctx)
				if err != nil {
					return err
				}
				if len(active) > 0 {
					o, err := Orders.Find[Order](ctx, item.OrderID)
					if err != nil {
						return err
					}
					for _, claim := range active {
						if err := applyReturnOutcome(ctx, o, claim, "review"); err != nil {
							return err
						}
					}
				}
				if err := observePaidRefund(ctx, Order{}, item, paymentgateways.Refund{}, "capture-reversed"); err != nil {
					return err
				}
				_, err = PaymentRefunds.WhereEq("attempt_id", item.ID).Where("state", "<>", paymentgateways.RefundSucceeded).Update(ctx, db.Values{"state": "review", "issue": "capture-reversed", "lease_token": nil, "lease_until": nil, "next_check_at": nil})
				return err
			}
			handled, err := matchReturnEvent(ctx, item, event)
			if err != nil || handled {
				return err
			}
			if err := rememberRefundEvent(ctx, item, event.IntentID); err != nil {
				return err
			}
			if event.RefundID != "" {
				_, err = PaymentRefunds.WhereEq("attempt_id", item.ID).WhereNull("return_refund_id").WhereNull("provider_refund_id").WhereEq("state", "queued").Update(ctx, db.Values{"provider_refund_id": event.RefundID})
			}
			return err
		}
		// A later approval must not authorize capture after manual review was requested.
		if provider == shopmodules.PayPal && item.State == "review" {
			return nil
		}
		if item.State == paymentgateways.Paid || item.State == paymentgateways.Expired {
			return nil
		}
		values := db.Values{"state": paymentgateways.Processing, "next_check_at": now}
		if event.SessionID != "" {
			values["session_id"] = event.SessionID
		}
		_, err = PaymentAttempts.WhereEq("id", item.ID).Update(ctx, values)
		return err
	})
}
