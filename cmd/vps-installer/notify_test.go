package main

import (
	"app/internal/vps"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestBackupNotification(t *testing.T) {
	old := time.Now().Add(-121 * time.Minute)
	h := vps.Health{Reachable: true, Registry: &old}
	if alert(h) != "backup" || alert(vps.Health{}) != "offline" {
		t.Fatal("alarm")
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Error("method")
		}
		w.WriteHeader(204)
	}))
	defer s.Close()
	t.Setenv("VPS_ALERT_URL", s.URL)
	if !notify(context.Background(), "test", alert(h), s.Client()) {
		t.Fatal("webhook")
	}
}
