package paypal

import (
	pg "app/support/paymentgateways"
	"context"
	"fmt"
	"net/url"
	"strings"
)

const captures = "/v2/payments/captures/"

func (g *Gateway) transaction(ctx context.Context, path, id string) (transaction, error) {
	var t transaction
	if !identifier.MatchString(id) {
		return t, invalid
	}
	if err := g.call(ctx, path+id, "", nil, &t); err != nil {
		return t, err
	}
	if t.ID != id {
		return t, invalid
	}
	return t, nil
}
func (g *Gateway) CreateRefund(ctx context.Context, id string, cents int64, currency, ref string) (pg.Refund, error) {
	t, err := g.transaction(ctx, captures, id)
	if err != nil {
		return pg.Refund{}, err
	}
	if (t.Status != "COMPLETED" && t.Status != "PARTIALLY_REFUNDED") || cents <= 0 || !g.SupportsCurrency(currency) || t.Amount.Currency != currency || t.Amount.cents() < cents || ref == "" {
		return pg.Refund{}, invalid
	}
	var r transaction
	if err = g.call(ctx, captures+id+"/refund", ref, object{"amount": money{currency, fmt.Sprintf("%d.%02d", cents/100, cents%100)}}, &r); err != nil {
		return pg.Refund{}, err
	}
	return r.refund(), nil
}
func (g *Gateway) InspectRefund(ctx context.Context, id string) (pg.Refund, error) {
	t, err := g.transaction(ctx, "/v2/payments/refunds/", id)
	return t.refund(), err
}
func (t transaction) parent() string {
	for _, l := range t.Links {
		u, err := url.Parse(l.Href)
		if err == nil && l.Rel == "up" && strings.HasPrefix(u.Path, captures) {
			id := strings.TrimPrefix(u.Path, captures)
			if identifier.MatchString(id) {
				return id
			}
		}
	}
	return ""
}
func (t transaction) refund() pg.Refund {
	r := pg.Refund{ID: t.ID, IntentID: t.parent(), Currency: t.Amount.Currency, Cents: t.Amount.cents()}
	switch t.Status {
	case "COMPLETED":
		r.State = pg.RefundSucceeded
	case "PENDING":
		r.State = pg.RefundPending
	case "FAILED", "CANCELLED":
		r.State = pg.RefundFailed
	}
	return r
}

// Captures expose aggregate status, not a complete list of refund IDs.
func (g *Gateway) ListRefunds(ctx context.Context, id string) (pg.RefundList, error) {
	t, err := g.transaction(ctx, captures, id)
	return pg.RefundList{More: t.Status != "COMPLETED", Partial: t.Status == "PARTIALLY_REFUNDED"}, err
}
