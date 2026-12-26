package checkout

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/support/operationlog"
	"app/support/paymentgateways"
)

const paidRefundCheckInterval = 24 * time.Hour

func reconcilePaidRefundHistory(ctx context.Context, attempt PaymentAttempt, gateway paymentgateways.Gateway) error {
	var result paymentgateways.Refund
	var issue string
	var err error
	if gateway == nil || gateway.Scope() != attempt.ProviderScope {
		err = errors.New("original payment provider is unavailable")
	} else {
		result, issue, err = findRefundInHistory(ctx, gateway, *attempt.IntentID, attempt)
		if err == nil {
			err = recordPaidRefundHistory(ctx, attempt, result, issue)
		}
	}
	if err == nil {
		return nil
	}
	delay := time.Duration(1<<min(attempt.Failures, 5)) * time.Minute
	_, releaseErr := PaymentAttempts.WhereEq("id", attempt.ID).WhereEq("lease_token", *attempt.LeaseToken).Update(ctx, db.Values{
		"lease_token": nil, "lease_until": nil, "failures": db.Raw("failures + 1"), "next_check_at": date.Now(ctx).Add(delay),
	})
	return errors.Join(err, releaseErr)
}

func recordPaidRefundHistory(ctx context.Context, claim PaymentAttempt, result paymentgateways.Refund, issue string) error {
	return operationlog.Transaction(ctx, func(ctx context.Context) error {
		operationlog.Observe(ctx, "refunds.history", claim.OrderID)
		order, err := Orders.LockForUpdate().Find[Order](ctx, claim.OrderID)
		if err != nil {
			return err
		}
		attempt, err := PaymentAttempts.LockForUpdate().Find[PaymentAttempt](ctx, claim.ID)
		if err != nil {
			return err
		}
		if attempt.LeaseToken == nil || *attempt.LeaseToken != *claim.LeaseToken {
			return nil
		}
		if order.PaymentStatus == "paid" && (issue != "" || result.ID != "") {
			if err := observePaidRefund(ctx, order, attempt, result, issue); err != nil {
				return err
			}
		}
		_, err = PaymentAttempts.WhereEq("id", attempt.ID).Update(ctx, db.Values{
			"lease_token": nil, "lease_until": nil, "failures": 0, "next_check_at": date.Now(ctx).Add(paidRefundCheckInterval),
		})
		return err
	})
}

func observePaidRefund(ctx context.Context, order Order, attempt PaymentAttempt, result paymentgateways.Refund, issue string) error {
	if issue == "" && result.ID != "" {
		// A rejected case refund remains in the provider history after the hold is released.
		linked, err := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereNotNull("return_refund_id").
			WhereEq("provider_refund_id", result.ID).First[OnlineRefund](ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if linked.ID != 0 {
			if linked.State == result.State && linked.AmountCents == result.Cents {
				return nil
			}
			issue = "refund-data-mismatch"
		}
	}
	query := PaymentRefunds.WhereEq("attempt_id", attempt.ID).WhereNull("return_refund_id")
	item, err := query.LockForUpdate().First[OnlineRefund](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if item.ID != 0 && item.State != paymentgateways.RefundFailed {
		return nil
	}
	if issue == "" && item.ProviderRefundID != nil && *item.ProviderRefundID == result.ID && result.State == paymentgateways.RefundFailed {
		return nil
	}
	if item.ID == 0 {
		item.IntentID = *attempt.IntentID
		item.ID, err = PaymentRefunds.InsertGetID(ctx, db.Values{
			"attempt_id": attempt.ID, "intent_id": item.IntentID, "reference": "retepromo-refund-" + rand.Text(),
		})
		if err != nil {
			return err
		}
	}
	item.ProviderRefundID = nil
	if issue == "" && result.State == "succeeded" {
		exists, err := ReturnRefunds.WhereEq("order_id", order.ID).Where("state", "<>", "failed").Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			issue = "unexpected-full-refund"
		}
	}
	if issue == "" {
		issue = refundResultIssue(order, item, attempt, result)
	}
	if issue != "" {
		_, err := query.Update(ctx, db.Values{"state": "review", "issue": issue, "provider_refund_id": nil, "next_check_at": nil})
		return err
	}
	return saveRefundResult(ctx, order, item, result)
}
