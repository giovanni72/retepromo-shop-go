package webhooks

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/services"
	"app/support/checkout"
	"app/support/paymentgateways"
)

func Payment(r *web.Request) *web.Response {
	const maxSize = 256 << 10
	provider := r.PathValue("provider")
	if shopmodules.Capability(provider) != shopmodules.PaymentGateway {
		return web.Abort(http.StatusNotFound)
	}
	gateway := services.From(r).PaymentGateways[provider]
	if gateway == nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxSize+1))
	if err != nil || len(body) > maxSize {
		return web.Abort(http.StatusBadRequest)
	}
	header := "X-Payment-Signature"
	if provider == shopmodules.Stripe {
		header = "Stripe-Signature"
	}
	if module, native := gateway.(*shopmodules.PaymentClient); native && module.SignatureHeader() != "" {
		header = module.SignatureHeader()
	}
	event, err := gateway.Event(body, r.Header.Get(header), date.Now(r))
	if errors.Is(err, paymentgateways.ErrInvalidEvent) {
		return web.Abort(http.StatusBadRequest)
	}
	if errors.Is(err, shopmodules.ErrUnavailable) {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if err != nil {
		return web.Fail(err)
	}
	if event.ID == "" {
		return web.NoContent()
	}
	err = checkout.RememberPaymentEvent(r, provider, gateway.Scope(), event)
	if err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
