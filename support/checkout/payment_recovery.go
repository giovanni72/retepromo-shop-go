package checkout

import (
	"context"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"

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
		return catalog.Invalid("session_id", "Inserisci l’identificativo della sessione di pagamento.")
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
		return catalog.Invalid("session_id", "Il provider originale del tentativo non è disponibile.")
	}
	result, err := gateway.Inspect(ctx, recovery.SessionID)
	if err != nil {
		return catalog.Invalid("session_id", "Il provider non ha confermato la sessione. Controlla l’identificativo e riprova.")
	}
	if result.State == paymentgateways.Approved {
		result.State = paymentgateways.Processing
	}
	if result.ID != recovery.SessionID {
		return invalidRecoveredSession()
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
			return invalidRecoveredSession()
		}
		return savePaymentResult(ctx, order, current, result, false)
	})
	if db.IsUniqueViolation(err) {
		return invalidRecoveredSession()
	}
	return err
}

func (recovery OnlineSessionRecovery) check(ctx context.Context, order Order, item PaymentAttempt) (bool, error) {
	if item.SessionID != nil {
		if *item.SessionID == recovery.SessionID {
			return false, nil
		}
		return false, catalog.Invalid("session_id", "Il tentativo è già collegato a un’altra sessione.")
	}
	if recovery.Revision != order.StatusRevision {
		return false, staleOrderStatus()
	}
	if !item.CanRecoverSession(order) {
		return false, catalog.Invalid("session_id", "Il tentativo non può più essere recuperato.")
	}
	if item.LeaseUntil != nil && item.LeaseUntil.After(date.Now(ctx)) {
		return false, catalog.Invalid("session_id", "È in corso una verifica del provider. Riprova tra poco.")
	}
	return true, nil
}

func validRecoveryIdentifier(id string) bool {
	return len(id) > 0 && len(id) <= 180 && id != "." && id != ".." && !strings.ContainsFunc(id, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.')
	})
}

func invalidRecoveredSession() error {
	return catalog.Invalid("session_id", "La sessione non corrisponde al tentativo di pagamento.")
}
