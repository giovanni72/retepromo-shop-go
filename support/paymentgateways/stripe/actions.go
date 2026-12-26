package stripe

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"app/support/paymentgateways"
)

var refundID = regexp.MustCompile(`^re_[0-9A-Za-z]{1,160}$`)

func (g *Gateway) Expire(ctx context.Context, id, reference string) (paymentgateways.Session, error) {
	if !g.validSessionID(id) {
		return paymentgateways.Session{}, errors.New("invalid Stripe Checkout Session identifier")
	}
	if err := g.verifyAccount(ctx); err != nil {
		return paymentgateways.Session{}, err
	}
	var response stripeSession
	err := g.request(ctx, http.MethodPost, "/checkout/sessions/"+id+"/expire", url.Values{}, "expire-"+reference, &response)
	if err != nil {
		// Expiring an already closed session is rejected. Retrieve the actual outcome in that race.
		current, inspectErr := g.Inspect(ctx, id)
		if inspectErr == nil && current.State != paymentgateways.Open {
			return current, nil
		}
		return current, errors.Join(err, inspectErr)
	}
	if response.ID != id {
		return paymentgateways.Session{}, errors.New("Stripe Checkout Session identifier changed")
	}
	return g.normalize(response)
}

func (g *Gateway) CreateRefund(ctx context.Context, intent string, cents int64, _, reference string) (paymentgateways.Refund, error) {
	if !intentID.MatchString(intent) || cents <= 0 || reference == "" {
		return paymentgateways.Refund{}, errors.New("invalid Stripe refund request")
	}
	if err := g.verifyAccount(ctx); err != nil {
		return paymentgateways.Refund{}, err
	}
	input := url.Values{"payment_intent": {intent}, "amount": {strconv.FormatInt(cents, 10)},
		"metadata[retepromo_refund]": {reference}}
	var result stripeRefund
	if err := g.request(ctx, http.MethodPost, "/refunds", input, reference, &result); err != nil {
		return paymentgateways.Refund{}, err
	}
	return result.normalize()
}

func (g *Gateway) InspectRefund(ctx context.Context, id string) (paymentgateways.Refund, error) {
	if !refundID.MatchString(id) {
		return paymentgateways.Refund{}, errors.New("invalid Stripe refund identifier")
	}
	if err := g.verifyAccount(ctx); err != nil {
		return paymentgateways.Refund{}, err
	}
	var result stripeRefund
	if err := g.request(ctx, http.MethodGet, "/refunds/"+id, nil, "", &result); err != nil {
		return paymentgateways.Refund{}, err
	}
	if result.ID != id {
		return paymentgateways.Refund{}, errors.New("Stripe refund identifier changed")
	}
	return result.normalize()
}

func (g *Gateway) ListRefunds(ctx context.Context, intent string) (paymentgateways.RefundList, error) {
	var list paymentgateways.RefundList
	if !intentID.MatchString(intent) {
		return list, errors.New("invalid Stripe PaymentIntent identifier")
	}
	if err := g.verifyAccount(ctx); err != nil {
		return list, err
	}
	var response struct {
		Object string         `json:"object"`
		Items  []stripeRefund `json:"data"`
		More   bool           `json:"has_more"`
	}
	query := url.Values{"payment_intent": {intent}, "limit": {"20"}}
	if err := g.request(ctx, http.MethodGet, "/refunds?"+query.Encode(), nil, "", &response); err != nil {
		return list, err
	}
	if response.Object != "list" {
		return list, errors.New("Stripe returned an invalid refund list")
	}
	list.More = response.More
	for _, row := range response.Items {
		refund, err := row.normalize()
		if err != nil || refund.IntentID != intent {
			return paymentgateways.RefundList{}, errors.New("Stripe returned an unrelated refund")
		}
		list.Items = append(list.Items, refund)
	}
	return list, nil
}

type stripeRefund struct {
	Metadata struct {
		Reference string `json:"retepromo_refund"`
	} `json:"metadata"`
	ID       string `json:"id"`
	Object   string `json:"object"`
	IntentID string `json:"payment_intent"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	Status   string `json:"status"`
}

func (row stripeRefund) normalize() (paymentgateways.Refund, error) {
	result := paymentgateways.Refund{Reference: row.Metadata.Reference, ID: row.ID, IntentID: row.IntentID, Cents: row.Amount, Currency: strings.ToUpper(row.Currency)}
	if row.Object != "refund" || !refundID.MatchString(row.ID) || !intentID.MatchString(row.IntentID) || row.Amount <= 0 {
		return result, errors.New("Stripe returned an invalid refund")
	}
	switch row.Status {
	case "pending", "requires_action":
		result.State = paymentgateways.RefundPending
	case "succeeded":
		result.State = paymentgateways.RefundSucceeded
	case "failed", "canceled":
		result.State = paymentgateways.RefundFailed
	default:
		return result, errors.New("Stripe returned an unknown refund status")
	}
	return result, nil
}
