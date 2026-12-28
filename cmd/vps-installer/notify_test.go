package main

import (
	"app/internal/shops"
	"app/internal/storagebox"
	"app/internal/vps"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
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

func TestBackupIssuesRespectPolicy(t *testing.T) {
	old := time.Now().Add(-3 * time.Hour)
	future := time.Now().Add(60 * 24 * time.Hour)
	box := &shops.BoxStatus{State: "online", PolicyChecked: true, Late: []string{"private.example / media", "@central / database", "other.example / database"}, Integrity: &storagebox.Integrity{Status: "error"}}
	reply := shops.Reply{Resources: shops.NodeResources{Box: box}, Backups: []shops.BackupReport{{Kind: "registry", Domain: "@registry", Verified: &old}}}
	h := vps.Health{Reachable: true, Internal: &future}
	applyBackupHealth(&h, reply)
	if alert(h) != "backup" || !slices.Equal(h.BackupIssues, []string{"integrity", "late-database", "late-media"}) {
		t.Fatal(h)
	}
	box.Late = nil
	box.Integrity.Status = "ok"
	h = vps.Health{Reachable: true, Internal: &future}
	applyBackupHealth(&h, reply)
	if alert(h) != "ok" {
		t.Fatal("valid customized registry interval", h)
	}
}
