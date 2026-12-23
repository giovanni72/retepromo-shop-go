package checkout

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/lang"

	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/operationlog"
	"app/support/paymentgateways"
)

type OnlineSessionRecovery struct {
	OrderID   int64
	AttemptID int64
	Revision  int64
	SessionID string
}

func (item PaymentAttempt) CanRecoverSession(order Order) bool {
	return item.StartedAt != nil && item.SessionID == nil && item.IntentID == nil &&
		item.State != paymentgateways.Paid && item.State != paymentgateways.Expired &&
		order.Status == "placed" && order.PaymentStatus == "pending" && order.Snapshot.V.Payment.Kind == OnlineCheckout
}

func (recovery OnlineSessionRecovery) Apply(ctx context.Context, administrator *models.User) error {
	if administrator == nil || !adminaccess.Current(ctx).Has(adminaccess.PaymentsManage) {
		return auth.Allow(false)
	}
	if !validRecoveryIdentifier(recovery.SessionID) {
		return catalog.Invalid("session_id", lang.Get(ctx, "Enter the payment session ID."))
	}
	attempt := PaymentAttempts.WhereEq("id", recovery.AttemptID).WhereEq("order_id", recovery.OrderID)
	ctx = db.Writer(ctx)
	item, err := attempt.First[PaymentAttempt](ctx)
	if err != nil {
		return err
	}
	order, err := Orders.Find[Order](ctx, recovery.OrderID)
	if err != nil {
		return err
	}
	if needed, err := recovery.check(ctx, order, item); !needed || err != nil {
		return err
	}
	gateway := services.From(ctx).PaymentGateways[item.ProviderID]
	if gateway == nil || gateway.Scope() != item.ProviderScope {
		return catalog.Invalid("session_id", lang.Get(ctx, "The original provider for this payment attempt is unavailable."))
	}
	result, err := gateway.Inspect(ctx, recovery.SessionID)
	if err != nil {
		return catalog.Invalid("session_id", lang.Get(ctx, "The provider did not confirm the session. Check the ID and try again."))
	}
	if result.State == paymentgateways.Approved {
		result.State = paymentgateways.Processing
	}
	if result.ID != recovery.SessionID {
		return invalidRecoveredSession(ctx)
	}

	err = operationlog.Transaction(operationlog.WithActor(ctx, administrator.ID), func(ctx context.Context) error {
		if _, err := adminaccess.LockActor(ctx, administrator, adminaccess.PaymentsManage); err != nil {
			return err
		}
		order, err := Orders.LockForUpdate().Find[Order](ctx, recovery.OrderID)
		if err != nil {
			return err
		}
		current, err := attempt.LockForUpdate().First[PaymentAttempt](ctx)
		if err != nil {
			return err
		}
		if needed, err := recovery.check(ctx, order, current); !needed || err != nil {
			return err
		}
		if current.ProviderID != item.ProviderID || current.ProviderScope != item.ProviderScope ||
			paymentResultIssue(order, current, result) != "" {
			return invalidRecoveredSession(ctx)
		}
		return savePaymentResult(ctx, order, current, result, false)
	})
	if db.IsUniqueViolation(err) {
		return invalidRecoveredSession(ctx)
	}
	return err
}

func (recovery OnlineSessionRecovery) check(ctx context.Context, order Order, item PaymentAttempt) (bool, error) {
	if item.SessionID != nil {
		if *item.SessionID == recovery.SessionID {
			return false, nil
		}
		return false, catalog.Invalid("session_id", lang.Get(ctx, "This attempt is already linked to another session."))
	}
	if recovery.Revision != order.StatusRevision {
		return false, staleOrderStatus(ctx)
	}
	if !item.CanRecoverSession(order) {
		return false, catalog.Invalid("session_id", lang.Get(ctx, "This attempt can no longer be recovered."))
	}
	if item.LeaseUntil != nil && item.LeaseUntil.After(date.Now(ctx)) {
		return false, catalog.Invalid("session_id", lang.Get(ctx, "The provider is running a check. Try again shortly."))
	}
	return true, nil
}

func validRecoveryIdentifier(id string) bool {
	return len(id) > 0 && len(id) <= 180 && id != "." && id != ".." && !strings.ContainsFunc(id, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.')
	})
}

func invalidRecoveredSession(ctx context.Context) error {
	return catalog.Invalid("session_id", lang.Get(ctx, "The session does not match the payment attempt."))
}
