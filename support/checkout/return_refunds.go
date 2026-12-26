package checkout

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
	"app/services"
	"app/support/paymentgateways"
	"app/support/regional"
)

type ReturnRefund struct {
	ID          int64      `json:"id"`
	ReturnID    int64      `json:"return_id"`
	OrderID     int64      `json:"order_id"`
	Cents       int64      `json:"cents"`
	Shipping    int64      `json:"shipping"`
	Method      string     `json:"method"`
	Reference   string     `json:"reference"`
	State       string     `json:"state"`
	Reason      string     `json:"reason"`
	PaidOn      string     `json:"paid_on"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
	CreatedAt   time.Time  `json:"created_at"`
}
type ReturnBalance struct {
	Paid      int64          `json:"paid"`
	Refunded  int64          `json:"refunded"`
	Reserved  int64          `json:"reserved"`
	Remaining int64          `json:"remaining"`
	Shipping  int64          `json:"shipping"`
	Suggested int64          `json:"suggested"`
	Online    bool           `json:"online"`
	Held      bool           `json:"held"`
	Refunds   []ReturnRefund `json:"refunds"`
}

func priceReturn(ctx context.Context, o Order, c *ReturnCase) error {
	others, err := Returns.WhereEq("order_id", o.ID).WhereEq("revision", o.CommercialRevision).Get[ReturnCase](ctx)
	if err != nil {
		return err
	}
	assigned := map[int]int{}
	for _, other := range others {
		for _, l := range other.Items.V {
			assigned[l.Position] += l.Approved
		}
	}
	for i := range c.Items.V {
		l := &c.Items.V[i]
		line := o.Snapshot.V.Lines[l.Position]
		start := assigned[l.Position]
		if start+l.Approved > line.Quantity || line.Totals == nil {
			return returnError(ctx, "Quantities or totals changed. Reload the order.")
		}
		share := func(n int64) int64 {
			return prorate(n, start+l.Approved, line.Quantity) - prorate(n, start, line.Quantity)
		}
		l.Gross, l.Tax, l.Discount = share(line.Gross), share(line.Tax), share(line.Discount)
	}
	return nil
}

func BalanceForReturn(ctx context.Context, o Order, c ReturnCase) (ReturnBalance, error) {
	b := ReturnBalance{Shipping: o.Snapshot.V.Shipping.Fee.Gross, Refunds: []ReturnRefund{}}
	if o.PaymentStatus == "paid" || o.PaymentStatus == StatusRefunded {
		b.Paid = o.GrossCents
	}
	if c.Kind == "cancel" {
		b.Suggested = max(0, b.Paid-b.Shipping)
	}
	for _, l := range c.Items.V {
		if c.Physical {
			b.Suggested += prorate(l.Gross, l.Received, l.Approved)
		} else {
			b.Suggested += l.Gross
		}
	}
	rows, err := ReturnRefunds.WhereEq("order_id", o.ID).OrderByDesc("id").Get[ReturnRefund](ctx)
	if err != nil {
		return b, err
	}
	for _, r := range rows {
		if r.ReturnID == c.ID || c.ID == 0 {
			b.Refunds = append(b.Refunds, r)
		}
		if r.State == "failed" {
			continue
		}
		b.Shipping -= r.Shipping
		if r.State == "succeeded" {
			b.Refunded += r.Cents
		} else {
			b.Reserved += r.Cents
			b.Held = true
		}
		if r.ReturnID == c.ID {
			b.Suggested -= r.Cents - r.Shipping
		}
	}
	if o.PaymentStatus == StatusRefunded {
		b.Refunded = b.Paid
	}
	a, err := OnlineAttempt(ctx, o.ID)
	if err != nil {
		return b, err
	}
	if a != nil {
		hold, err := PaymentRefunds.WhereEq("attempt_id", a.ID).WhereIn("state", []string{"queued", "pending", "review"}).Exists(ctx)
		if err != nil {
			return b, err
		}
		b.Held = b.Held || hold
		g := services.From(ctx).PaymentGateways[a.ProviderID]
		b.Online = g != nil && g.Scope() == a.ProviderScope && a.State == paymentgateways.Paid && a.IntentID != nil
	}
	b.Remaining = max(0, b.Paid-b.Refunded-b.Reserved)
	b.Shipping = min(b.Remaining, max(0, b.Shipping))
	b.Suggested = min(b.Remaining, max(0, b.Suggested))
	return b, nil
}

func refundReturn(ctx context.Context, o Order, c ReturnCase, admin *models.User, in ReturnChange) error {
	if !in.Confirm || o.Status != "placed" || o.PaymentStatus != "paid" || o.CommercialRevision != c.Revision || c.Stage != "refund" && c.Stage != "receiving" || o.Unshipped() != (c.Kind == "cancel") {
		return returnError(ctx, "Refund unavailable. Check order status and confirm the operation.")
	}
	if c.Physical && !hasReceipt(c) {
		return returnError(ctx, "Record the return receipt first.")
	}
	online := in.Action == "online"
	var a PaymentAttempt
	if o.Snapshot.V.Payment.Kind == OnlineCheckout {
		var err error
		a, err = PaymentAttempts.WhereEq("order_id", o.ID).LockForUpdate().First[PaymentAttempt](ctx)
		if err != nil || a.AmountCents != o.GrossCents || a.Currency != o.Snapshot.V.Currency || a.ProviderID != o.Snapshot.V.Payment.ProviderID || a.ProviderScope != o.Snapshot.V.Payment.ProviderScope || a.IntentID == nil || a.State != paymentgateways.Paid {
			return returnError(ctx, "Check the original payment.")
		}
		if !online {
			exists, err := PaymentRefunds.WhereEq("attempt_id", a.ID).WhereEq("provider_refund_id", strings.TrimSpace(in.Reference)).Exists(ctx)
			if err != nil {
				return err
			}
			if exists {
				return returnError(ctx, "Refund already recorded.")
			}
		}
		if a.LeaseToken != nil && a.LeaseUntil != nil && a.LeaseUntil.After(date.Now(ctx)) {
			return returnError(ctx, "Payment verification in progress. Try again shortly.")
		}
	}
	b, err := BalanceForReturn(ctx, o, c)
	if err != nil {
		return err
	}
	if b.Held || in.Amount <= 0 || in.Amount > b.Remaining || in.Shipping < 0 || in.Shipping > min(in.Amount, b.Shipping) || c.Kind == "cancel" && (in.Amount != b.Paid || in.Shipping != b.Shipping) {
		return returnError(ctx, "Check amount, shipping and pending actions. Cancellation requires a full refund.")
	}
	reason := strings.TrimSpace(in.Message)
	if online && len([]rune(reason)) > 1000 {
		return returnError(ctx, "Invalid message or attachment.")
	}
	if reason == "" && in.Amount-in.Shipping != b.Suggested {
		return returnError(ctx, "Explain why the refund differs from the suggested amount.")
	}
	if reason == "" {
		reason = c.Reason
	}
	now := date.Now(ctx)
	ref, method := strings.TrimSpace(in.Reference), strings.TrimSpace(in.Method)
	fields := db.Values{"order_id": o.ID, "return_id": c.ID, "admin_id": admin.ID, "cents": in.Amount, "shipping": in.Shipping, "reason": reason, "created_at": now}
	if online {
		if !b.Online || a.ID == 0 {
			return returnError(ctx, "Original payment account unavailable.")
		}
		ref, method = "rp-"+rand.Text(), a.ProviderID
		fields["state"], fields["paid_on"] = "pending", ""
	} else {
		region, err := regional.Load(ctx)
		if err != nil {
			return err
		}
		loc, err := time.LoadLocation(region.TimeZone)
		if err != nil {
			return err
		}
		_, err = time.Parse(time.DateOnly, in.PaidOn)
		if err != nil || in.PaidOn > now.In(loc).Format(time.DateOnly) || in.PaidOn < o.CreatedAt.In(loc).Format(time.DateOnly) || ref == "" || len(ref) > 150 || method == "" || len(method) > 80 {
			return returnError(ctx, "Check the date, method and reference of the completed refund.")
		}
		exists, err := ReturnRefunds.WhereEq("order_id", o.ID).WhereEq("reference", ref).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return returnError(ctx, "Refund already recorded.")
		}
		fields["state"], fields["paid_on"], fields["confirmed_at"] = "succeeded", in.PaidOn, now
	}
	fields["method"], fields["reference"] = method, ref
	id, err := ReturnRefunds.InsertGetID(ctx, fields)
	if err != nil {
		return err
	}
	if online {
		if err := PaymentRefunds.Insert(ctx, db.Values{"return_refund_id": id, "attempt_id": a.ID, "amount_cents": in.Amount, "intent_id": *a.IntentID, "reference": ref, "requested_at": now, "next_check_at": now, "admin_id": admin.ID, "reason": reason}); err != nil {
			return err
		}
		c.Stage = "pending"
		if _, err := recordReturnEvent(ctx, o, c.ID, admin, "online", "Rimborso avviato · "+returnAmount(o, in.Amount), false, nil); err != nil {
			return err
		}
		return saveReturn(ctx, c, admin)
	}
	return finishReturnRefund(ctx, o, c, in.Amount, admin, &admin.ID)
}

func hasReceipt(c ReturnCase) bool {
	for _, l := range c.Items.V {
		if l.Received > 0 {
			return true
		}
	}
	return false
}

func returnAmount(o Order, cents int64) string {
	return fmt.Sprintf("%d,%02d %s", cents/100, cents%100, o.Snapshot.V.Currency)
}

func finishReturnRefund(ctx context.Context, o Order, c ReturnCase, cents int64, admin *models.User, adminID *int64) error {
	b, err := BalanceForReturn(ctx, o, c)
	if err != nil {
		return err
	}
	if b.Refunded > b.Paid || b.Reserved != 0 {
		return errors.New("invalid return refund balance")
	}
	c.Stage = "closed"
	if c.incomplete() {
		c.Stage = "receiving"
	}
	if b.Refunded == b.Paid {
		if err := settleRefund(ctx, o, adminID, fmt.Sprintf("Pratica RES-%04d", c.ID), true); err != nil {
			return err
		}
	}
	body := "Rimborso confermato · " + returnAmount(o, cents)
	if c.Stage == "closed" {
		body += " · Pratica chiusa"
	}
	if _, err := recordReturnEvent(ctx, o, c.ID, admin, "confirmed", body, false, nil); err != nil {
		return err
	}
	return saveReturn(ctx, c, admin)
}

func applyReturnOutcome(ctx context.Context, o Order, item OnlineRefund, state string) error {
	r, err := ReturnRefunds.LockForUpdate().Find[ReturnRefund](ctx, *item.ReturnRefundID)
	if err != nil {
		return err
	}
	if r.OrderID != o.ID || r.Reference != item.Reference || r.Cents != item.AmountCents || r.State == "succeeded" || r.State == "failed" {
		return errors.New("inconsistent return payment")
	}
	c, err := Returns.LockForUpdate().Find[ReturnCase](ctx, r.ReturnID)
	if err != nil {
		return err
	}
	fields := db.Values{"state": state}
	if state == "succeeded" {
		fields["confirmed_at"] = date.Now(ctx)
	}
	if _, err := ReturnRefunds.WhereEq("id", r.ID).Update(ctx, fields); err != nil {
		return err
	}
	if state == "succeeded" {
		return finishReturnRefund(ctx, o, c, r.Cents, nil, item.AdminID)
	}
	if state == "pending" {
		return nil
	}
	body := "Rimborso da verificare. Controlla il conto originale."
	c.Stage = "review"
	if state == "failed" {
		c.Stage = "refund"
		if c.incomplete() {
			c.Stage = "receiving"
		}
		body = "Rimborso non riuscito · " + returnAmount(o, r.Cents)
	}
	if _, err := recordReturnEvent(ctx, o, c.ID, nil, state, body, false, nil); err != nil {
		return err
	}
	return saveReturn(ctx, c, nil)
}

func retryReturnRefund(ctx context.Context, o Order, c ReturnCase, admin *models.User, in ReturnChange) error {
	if c.Stage != "review" || !in.Confirm {
		return returnError(ctx, "Return operation unavailable.")
	}
	r, err := ReturnRefunds.WhereEq("return_id", c.ID).WhereEq("state", "review").First[ReturnRefund](ctx)
	if err != nil {
		return err
	}
	item, err := PaymentRefunds.WhereEq("return_refund_id", r.ID).LockForUpdate().First[OnlineRefund](ctx)
	if err != nil {
		return err
	}
	if item.Issue == "capture-reversed" || item.State != "review" {
		return returnError(ctx, "Check the original transaction.")
	}
	fields := db.Values{"state": "queued", "next_check_at": date.Now(ctx), "failures": 0}
	if item.ProviderRefundID == nil {
		ref := strings.TrimSpace(in.Reference)
		if ref == "" || len(ref) > 180 {
			return returnError(ctx, "Enter the provider refund ID.")
		}
		exists, err := PaymentRefunds.WhereEq("attempt_id", item.AttemptID).WhereEq("provider_refund_id", ref).Exists(ctx)
		if err != nil {
			return err
		}
		if exists {
			return returnError(ctx, "Refund reference already linked.")
		}
		alreadyRecorded, err := ReturnRefunds.WhereEq("order_id", o.ID).WhereEq("reference", ref).Exists(ctx)
		if err != nil {
			return err
		}
		if alreadyRecorded {
			return returnError(ctx, "Refund already recorded.")
		}
		fields["inspection_id"] = ref
	} else if ref := strings.TrimSpace(in.Reference); ref != "" && ref != *item.ProviderRefundID {
		return returnError(ctx, "Check the original transaction.")
	}
	if _, err = PaymentRefunds.WhereEq("id", item.ID).Update(ctx, fields); err != nil {
		return err
	}
	if _, err = ReturnRefunds.WhereEq("id", r.ID).Update(ctx, db.Values{"state": "pending"}); err != nil {
		return err
	}
	c.Stage = "pending"
	if _, err = recordReturnEvent(ctx, o, c.ID, admin, "recheck", "Richiesta verifica del rimborso presso il fornitore.", true, nil); err != nil {
		return err
	}
	return saveReturn(ctx, c, admin)
}
