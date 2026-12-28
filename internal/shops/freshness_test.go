package shops

import (
	"app/internal/storagebox"
	"testing"
	"time"
)

func TestBackupDeadlines(t *testing.T) {
	p := DefaultBackupPolicy()
	now := time.Now()
	old := now.Add(-80 * time.Minute)
	s := []Store{{Domain: "test.shop"}, {Domain: "gone.shop", Removal: "pending"}}
	reports := []BackupReport{{Domain: "@registry", Kind: "registry", Verified: &now}, {Domain: "test.shop", Kind: "database", Verified: &old}}
	late := p.overdue(now, reports, s, true)
	if len(late) != 6 {
		t.Fatal(late)
	}
	b := BoxStatus{State: "online", Late: late, Integrity: &storagebox.Integrity{Status: "error"}}
	if len((thresholds{85, 85, 85, 90}).alerts(Node{Online: true, Resources: NodeResources{Box: &b}})) != 2 {
		t.Fatal("missing alarm")
	}
}
