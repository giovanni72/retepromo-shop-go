package bootstrap

import (
	"errors"
	"log/slog"
	"testing"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"
	"go.laravel.com/webtest"
)

func TestJSONErrorsKeepInternalDetailsPrivateInDebugMode(t *testing.T) {
	router := routing.New()
	router.Get("/failure", func(*web.Request) *web.Response {
		return web.Fail(errors.New("private database detail"))
	})
	handler, err := router.Handler()
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.App.Debug = true
	client := webtest.New(t, &web.Kernel{Handler: handler, Config: cfg, Logger: slog.New(slog.DiscardHandler), Errors: options().Errors})
	client.WithHeader("X-Request-Id", "debug-test").GetJSON("/failure").AssertStatus(500).
		AssertExactJSON(map[string]any{"status": 500, "message": "Server Error", "request_id": "debug-test"})
}
