package feature_test

import (
	"testing"

	laravel "go.laravel.com"

	"app/tests"
)

func TestTheAPIReportsLaravelsVersion(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/version").AssertOK().AssertJSON(map[string]string{"laravel": laravel.Version})
}

func TestJSONErrorsIncludeRequestReference(t *testing.T) {
	client := tests.New(t).WithHeader("X-Request-Id", "request-test-42")
	client.GetJSON("/api/missing").AssertNotFound().AssertHeader("X-Request-Id", "request-test-42").
		AssertHeader("Cache-Control", "no-store").AssertJSONPath("request_id", "request-test-42").AssertJSONPath("status", 404).
		AssertJSONPath("message", "Not Found").AssertJSONMissingPath("trace")
	client.WithPrecognition().WithHeader("Precognition-Validate-Only", "email").PostJSON("/register", map[string]string{"email": "invalid"}).
		AssertUnprocessable().AssertJSONPath("status", 422).AssertJSONPath("request_id", "request-test-42").
		AssertJSONPath("errors.email.0", "Inserisci un indirizzo email valido.").AssertJSONMissingPath("errors.password")
}
