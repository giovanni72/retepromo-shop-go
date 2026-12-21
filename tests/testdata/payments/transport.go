// Included exclusively by the disposable shop network test builds.
package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
)

type fixtureTransport struct{}

func init() { http.DefaultTransport = fixtureTransport{} }
func (fixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	user, pass, _ := r.BasicAuth()
	var data string
	switch {
	case r.Method == "GET" && r.URL.Host == "api.stripe.com" && r.URL.Path == "/v1/account" && user == "sk_test_fixture":
		data = `{"id":"acct_demo"}`
	case r.Method == "POST" && r.URL.Host == "api-m.sandbox.paypal.com" && r.URL.Path == "/v1/oauth2/token" && user == "client_fixture" && pass == "secret_fixture":
		data = `{"access_token":"test","expires_in":300}`
	case r.Method == "GET" && r.URL.Host == "api-m.sandbox.paypal.com" && r.URL.Path == "/v1/notifications/webhooks/hook_fixture" && r.Header.Get("Authorization") == "Bearer test":
		data = `{"id":"hook_fixture","url":"http://assistito.test/api/payments/payment-paypal/webhook","event_types":[{"name":"*"}]}`
	default:
		return nil, errors.New("unexpected test provider request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
}
