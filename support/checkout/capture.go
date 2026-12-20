package checkout

import (
	"context"
	"errors"
	"time"

	pg "app/support/paymentgateways"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

// Only bring forward a normal open-session check. Preserve backoff after provider errors.
func RefreshHostedPayment(ctx context.Context, item PaymentAttempt) error {
	_, err := PaymentAttempts.WhereEq("id", item.ID).WhereEq("state", pg.Open).WhereEq("failures", 0).
		WhereNull("lease_token").WhereNull("cancel_requested_at").WhereNull("capture_requested_at").
		Update(ctx, db.Values{"next_check_at": date.Now(ctx)})
	return err
}

// A persisted request marks the point after which cancellation alone cannot
// prove that no funds were taken. Retries reuse the immutable attempt reference.
func reconcileCapture(ctx context.Context, item PaymentAttempt, gateway pg.Gateway, s pg.Session) error {
	now := date.Now(ctx)
	closing := item.CancelRequestedAt != nil || !now.Before(item.ExpiresAt)
	if !matchesPayment(item, s) || item.PendingCaptureID != nil && *item.PendingCaptureID != s.Intent {
		return deferPayment(ctx, item, "payment-data-mismatch", true)
	}
	if item.CaptureRequestedAt != nil && s.State == pg.Open {
		return deferPayment(ctx, item, "capture-unconfirmed", true)
	}
	if s.State == pg.Approved && item.SessionID == nil {
		s.State = pg.Processing
	}
	if closing && (s.State == pg.Open || s.State == pg.Approved) {
		if item.CaptureRequestedAt != nil {
			return deferPayment(ctx, item, "capture-unconfirmed", true)
		}
		s.State, s.URL = pg.Expired, ""
	}
	if s.State == pg.Approved {
		capture, ok := gateway.(pg.CaptureGateway)
		if !ok || item.CaptureRequestedAt != nil && !now.Before(item.CaptureRequestedAt.Add(2*time.Hour)) {
			return deferPayment(ctx, item, "capture-unconfirmed", true)
		}
		order, err := Orders.Find[Order](db.Writer(ctx), item.OrderID)
		if err != nil {
			return errors.Join(err, deferPayment(ctx, item, "order-unavailable", false))
		}
		s.State = pg.Processing
		if issue := paymentResultIssue(order, item, s); issue != "" {
			return deferPayment(ctx, item, issue, true)
		}
		now = date.Now(ctx)
		claim := PaymentAttempts.WhereEq("id", item.ID).WhereEq("lease_token", *item.LeaseToken).
			WhereEq("session_id", s.ID).WhereNull("cancel_requested_at").
			Where("expires_at", ">", now).Where("lease_until", ">", now).
			WhereIn("state", []string{pg.Open, pg.Processing})
		changed, err := claim.Update(ctx, db.Values{"capture_requested_at": db.Raw("coalesce(capture_requested_at, ?)", now), "state": pg.Processing, "hosted_url": "", "lease_until": now.Add(time.Minute)})
		if err != nil || changed != 1 {
			return err
		}
		s, err = capture.Capture(ctx, s.ID, item.Reference)
		if err != nil {
			return errors.Join(err, deferPayment(ctx, item, "capture-unconfirmed", false))
		}
		if s.State == pg.Approved || s.State == pg.Open {
			return deferPayment(ctx, item, "capture-unconfirmed", false)
		}
	}
	if err := applyPaymentResult(ctx, item, s); err != nil {
		return errors.Join(err, deferPayment(ctx, item, "outcome-not-applied", false))
	}
	return nil
}
