package bootstrap

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactAccountLinksInRequestLogs(t *testing.T) {
	var output bytes.Buffer
	handler, err := redactAccountLinkLogs(slog.NewTextHandler(&output, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(handler).With("request_id", "test")
	logger.Info("GET /reset-password/customer-secret 200")
	logger.Info("GET /admin/reset-password/admin-secret 200")
	logger.Info("POST /reset-password 303")
	logger.With("path", "/register/activation/active-secret").Info("GET /register/activation/active-secret 200",
		slog.Group("request", "url", "https://example.test/register/activation/second-secret"))

	log := output.String()
	if strings.Contains(log, "customer-secret") || strings.Contains(log, "admin-secret") ||
		strings.Contains(log, "active-secret") || strings.Contains(log, "second-secret") {
		t.Fatal("the log contains an account token")
	}
	for _, message := range []string{
		"GET /reset-password/[redacted] 200",
		"GET /admin/reset-password/[redacted] 200",
		"POST /reset-password 303",
		"GET /register/activation/[redacted] 200",
		"path=/register/activation/[redacted]",
	} {
		if !strings.Contains(log, message) {
			t.Errorf("missing sanitized message %q", message)
		}
	}
}
