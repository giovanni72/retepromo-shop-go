package webhooks

import (
	"encoding/json"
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
	signature := r.Header.Get(header)
	if provider == shopmodules.PayPal {
		fields := map[string]string{"auth_algo": "Paypal-Auth-Algo", "cert_url": "Paypal-Cert-Url", "transmission_id": "Paypal-Transmission-Id", "transmission_sig": "Paypal-Transmission-Sig", "transmission_time": "Paypal-Transmission-Time"}
		for key, name := range fields {
			values := r.Header.Values(name)
			if len(values) != 1 || len(values[0]) > 2048 || values[0] == "" {
				return web.Abort(http.StatusBadRequest)
			}
			fields[key] = values[0]
		}
		raw, _ := json.Marshal(fields)
		signature = string(raw)
	}
	event, err := gateway.Event(body, signature, date.Now(r))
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
	if errors.Is(err, checkout.ErrPaymentNotReady) {
		return web.Abort(http.StatusServiceUnavailable)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.NoContent()
}
