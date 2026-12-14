package checkout

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/services"
	"app/support/paymentgateways"
)

func (item PaymentAttempt) UsesElements() bool {
	return item.Presentation == paymentgateways.ElementsPresentation
}

func (item PaymentAttempt) CanStart(ctx context.Context, order Order) bool {
	return !order.SupplierPending && order.Status == "placed" && order.PaymentStatus == "pending" && item.CancelRequestedAt == nil &&
		date.Now(ctx).Before(item.ExpiresAt) && (item.State == "creating" || item.State == paymentgateways.Open)
}

func ElementsKey(ctx context.Context, item PaymentAttempt) string {
	gateway := elementsGateway(ctx, item)
	if gateway == nil {
		return ""
	}
	return gateway.ElementsKey()
}

func elementsGateway(ctx context.Context, item PaymentAttempt) paymentgateways.ElementsGateway {
	gateway := services.From(ctx).PaymentGateways[item.ProviderID]
	elements, ok := gateway.(paymentgateways.ElementsGateway)
	if !item.UsesElements() || !ok || gateway.Scope() != item.ProviderScope ||
		!paymentgateways.ValidElementsKey(elements.ElementsKey()) {
		return nil
	}
	return elements
}

type ElementsSession struct {
	ClientSecret string `json:"client_secret,omitempty"`
	Pending      bool   `json:"pending,omitempty"`
}

func OpenElementsSession(ctx context.Context, order Order, item PaymentAttempt) (ElementsSession, error) {
	ctx = db.Writer(ctx)
	gateway := elementsGateway(ctx, item)
	if gateway == nil || !item.CanStart(ctx, order) {
		return ElementsSession{}, nil
	}
	attempt, err := ProgressOnlinePayment(ctx, order.ID)
	if err != nil || attempt == nil || !attempt.CanStart(ctx, order) {
		return ElementsSession{}, err
	}
	if attempt.State == "creating" {
		return ElementsSession{Pending: true}, nil
	}
	if attempt.SessionID == nil {
		return ElementsSession{}, nil
	}
	result, secret, err := gateway.InspectElements(ctx, *attempt.SessionID)
	if err != nil {
		return ElementsSession{}, err
	}
	if paymentResultIssue(order, *attempt, result) != "" {
		return ElementsSession{}, errors.New("inconsistent Checkout Elements session")
	}
	if result.State != paymentgateways.Open {
		return ElementsSession{}, nil
	}
	if secret == "" || len(secret) > 4096 || strings.ContainsFunc(secret, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return ElementsSession{}, errors.New("missing or invalid Checkout Elements secret")
	}
	current, err := Orders.Find[Order](ctx, order.ID)
	if err != nil {
		return ElementsSession{}, err
	}
	latest, err := OnlineAttempt(ctx, order.ID)
	if err != nil || latest == nil {
		return ElementsSession{}, err
	}
	if latest.State != paymentgateways.Open || !latest.CanStart(ctx, current) ||
		latest.SessionID == nil || *latest.SessionID != result.ID || paymentResultIssue(current, *latest, result) != "" {
		return ElementsSession{}, nil
	}
	return ElementsSession{ClientSecret: secret}, nil
}
