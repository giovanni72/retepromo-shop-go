package shops

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupPolicy(t *testing.T) {
	n := Network{root: t.TempDir()}
	p, e := n.BackupPolicy()
	if e != nil || p != DefaultBackupPolicy() {
		t.Fatal(p, e)
	}
	p.StartUTC = 23
	p.Window = 2
	if !p.fullWindow(time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC)) || p.fullWindow(time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)) {
		t.Fatal("mezzanotte")
	}
	if e = n.SetBackupPolicy(p); e != nil {
		t.Fatal(e)
	}
	if q, e := n.BackupPolicy(); q != p || e != nil {
		t.Fatal(q, e)
	}
	p.Hourly = 0
	if n.SetBackupPolicy(p) == nil {
		t.Fatal("retention")
	}
	if e = os.WriteFile(filepath.Join(n.root, "backup-policy.json"), []byte("{}"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = n.BackupPolicy(); e == nil {
		t.Fatal("profilo danneggiato")
	}
}
