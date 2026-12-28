package shops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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
func TestStorageBoxCapacity(t *testing.T) {
	b := BoxStatus{}
	b.capacity("sftp> df .\n1K-blocks Used Available (root) Capacity\n 10000 9000 1000 850 90%\n")
	if b.Total != 10000 || b.Free != 850 {
		t.Fatal(b)
	}
	if len((thresholds{85, 85, 85, 90}).alerts(Node{Online: true, Resources: NodeResources{Box: &b}})) < 2 {
		t.Fatal("quota")
	}
}
func TestStorageBoxRotation(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	v := vault{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "rotation-test"}
	n := Network{repository: v}
	n.probeBox(t.Context(), v, true)
	if n.boxStatus().Total == 0 {
		t.Fatal("capacità SFTP assente")
	}
	p := DefaultBackupPolicy()
	if rotateBox(t.Context(), v, p) == nil {
		t.Fatal("attivazione esplicita")
	}
	// Exercise pruning of expired data and protection of a pending snapshot.
	for _, day := range []string{"2023-01-01", "2024-01-01"} {
		cmd := v.Command(t.Context(), "backup", "--host", v.Node, "--tag", "rp-v1,verified", "--time", day+" 12:00:00", "--stdin")
		cmd.Stdin = strings.NewReader(day)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v %s", err, out)
		}
	}
	for _, tag := range []string{"rp-v1,pending", "rp-v1,pending,protected"} {
		cmd := v.Command(t.Context(), "backup", "--host", v.Node, "--tag", tag, "--time", "2023-02-02 12:00:00", "--stdin")
		cmd.Stdin = strings.NewReader(tag)
		if e := cmd.Run(); e != nil {
			t.Fatal(e)
		}
	}
	p.Rotate = true
	p.Hourly, p.Daily, p.Weekly, p.Monthly = 1, 1, 1, 1
	if e := rotateBox(t.Context(), v, p); e != nil {
		t.Fatal(e)
	}
	raw, err := v.Command(t.Context(), "snapshots", "--json", "--host", v.Node).Output()
	var snapshots []struct {
		Time time.Time
		Tags []string
	}
	if err != nil || json.Unmarshal(raw, &snapshots) != nil || len(snapshots) != 2 || !strings.Contains(string(raw), "protected") || !strings.Contains(string(raw), "2024-01-01") {
		t.Fatal("rotazione errata", err, snapshots)
	}
}
func TestWALFailureAlert(t *testing.T) {
	n := Node{Online: true, Resources: NodeResources{WAL: &WALStatus{Enabled: true, Error: true}}}
	if len((thresholds{}).alerts(n)) != 1 {
		t.Fatal("manca notifica WAL")
	}
	n.Resources.WAL.Error = false
	if len((thresholds{}).alerts(n)) != 0 {
		t.Fatal("rientro WAL")
	}
}
