package checkout

import (
	"context"
	"database/sql"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/shopmodules"
	"app/support/paymentgateways"
)

func refundCents(item OnlineRefund, a PaymentAttempt) int64 {
	if item.ReturnRefundID != nil {
		return item.AmountCents
	}
	return a.AmountCents
}

// Never adopt an unrelated refund solely because its amount matches the requested amount.
func returnProviderHistory(ctx context.Context, g paymentgateways.Gateway, item OnlineRefund, a PaymentAttempt) (paymentgateways.Refund, string, error) {
	var empty paymentgateways.Refund
	if item.AmountCents <= 0 || item.AmountCents > a.AmountCents {
		return empty, "refund-data-mismatch", nil
	}
	list, err := g.ListRefunds(ctx, item.IntentID)
	if err != nil {
		return empty, "", err
	}
	previous, err := PaymentRefunds.WhereEq("attempt_id", a.ID).WhereEq("state", "succeeded").Get[OnlineRefund](ctx)
	if err != nil {
		return empty, "", err
	}
	known := map[string]int64{}
	for _, p := range previous {
		if p.ProviderRefundID == nil || p.ReturnRefundID == nil {
			return empty, "ambiguous-refund-history", nil
		}
		known[*p.ProviderRefundID] = p.AmountCents
	}
	if a.ProviderID == shopmodules.PayPal && list.Partial && len(known) > 0 {
		for id, cents := range known {
			prior, err := g.InspectRefund(ctx, id)
			if err != nil {
				return empty, "", err
			}
			if prior.ID != id || prior.IntentID != item.IntentID || prior.Currency != a.Currency || prior.State != "succeeded" || prior.Cents != cents {
				return empty, "refund-data-mismatch", nil
			}
		}
		return empty, "", nil
	}
	if list.More {
		return empty, "ambiguous-refund-history", nil
	}
	var matched paymentgateways.Refund
	for _, r := range list.Items {
		if r.ID == "" || r.IntentID != item.IntentID || r.Currency != a.Currency {
			return empty, "refund-data-mismatch", nil
		}
		if r.Reference == item.Reference {
			if matched.ID != "" || r.Cents != item.AmountCents {
				return empty, "ambiguous-refund-history", nil
			}
			matched = r
			continue
		}
		if r.State == "failed" {
			continue
		}
		if r.State != "succeeded" || known[r.ID] != r.Cents || r.Cents < 1 {
			return empty, "unknown-provider-refund", nil
		}
		delete(known, r.ID)
	}
	if len(known) > 0 {
		return empty, "incomplete-refund-history", nil
	}
	return matched, "", nil
}

func matchReturnEvent(ctx context.Context, a PaymentAttempt, event paymentgateways.Event) (bool, error) {
	q := PaymentRefunds.WhereEq("attempt_id", a.ID).WhereNotNull("return_refund_id")
	if event.RefundID != "" {
		found, err := q.WhereEq("provider_refund_id", event.RefundID).First[OnlineRefund](ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if found.ID != 0 {
			_, err = q.WhereEq("id", found.ID).WhereEq("state", "pending").Update(ctx, db.Values{"next_check_at": date.Now(ctx)})
			return true, err
		}
	}
	active, err := q.WhereIn("state", []string{"queued", "pending", "review"}).First[OnlineRefund](ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if active.ID != 0 {
		if active.ProviderRefundID != nil && event.RefundID != "" {
			return true, observePaidRefund(ctx, Order{}, a, paymentgateways.Refund{}, "unknown-provider-refund")
		}
		_, err = q.WhereEq("id", active.ID).Where("state", "<>", "review").Update(ctx, db.Values{"next_check_at": date.Now(ctx)})
		return true, err
	}
	prior, err := q.WhereEq("state", "succeeded").Exists(ctx)
	if err != nil {
		return false, err
	}
	if !prior {
		if event.RefundID != "" {
			return false, nil
		}
		failed, err := q.WhereEq("state", paymentgateways.RefundFailed).Exists(ctx)
		if err != nil || !failed {
			return false, err
		}
		// Some notifications only identify the payment. Reconcile its history without creating a second refund.
		_, err = PaymentAttempts.WhereEq("id", a.ID).Update(ctx, db.Values{"next_check_at": date.Now(ctx)})
		return true, err
	}
	if event.RefundID != "" {
		return true, observePaidRefund(ctx, Order{}, a, paymentgateways.Refund{}, "unknown-provider-refund")
	}
	return true, nil
}
