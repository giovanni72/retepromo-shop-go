package bootstrap

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestRedactPasswordResetRequestLog(t *testing.T) {
	var output bytes.Buffer
	handler, err := redactPasswordResetLogs(slog.NewTextHandler(&output, nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(handler).With("request_id", "test")
	logger.Info("GET /reset-password/customer-secret 200")
	logger.Info("GET /admin/reset-password/admin-secret 200")
	logger.Info("POST /reset-password 303")

	log := output.String()
	if strings.Contains(log, "customer-secret") || strings.Contains(log, "admin-secret") {
		t.Fatal("the log contains a password reset token")
	}
	for _, message := range []string{
		"GET /reset-password/[redacted] 200",
		"GET /admin/reset-password/[redacted] 200",
		"POST /reset-password 303",
	} {
		if !strings.Contains(log, message) {
			t.Errorf("missing sanitized message %q", message)
		}
	}
}
