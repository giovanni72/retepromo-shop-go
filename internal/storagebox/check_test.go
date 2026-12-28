package storagebox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMissingProfileNeverPasses(t *testing.T) {
	m := Manager{Node: "node1", Home: t.TempDir()}
	if !errors.Is(m.Check(t.Context()), ErrUnconfigured) {
		t.Fatal("missing profile")
	}
}

func TestMaintenanceWindow(t *testing.T) {
	m := Manager{Home: t.TempDir(), Node: "node1"}
	if e := os.Mkdir(filepath.Join(m.Home, "shops"), 0700); e != nil {
		t.Fatal(e)
	}
	test := func(hour int, want bool) {
		t.Helper()
		ok, err := m.maintenanceWindow(time.Date(2026, 1, 1, hour, 10, 0, 0, time.UTC))
		if err != nil || ok != want {
			t.Fatal(hour, ok, err)
		}
	}
	test(3, false)
	test(6, true)
	policy := filepath.Join(m.Home, "shops", "backup-policy.json")
	if e := os.WriteFile(policy, []byte(`{"startUTC":23,"window":3}`), 0600); e != nil {
		t.Fatal(e)
	}
	test(0, false)
	test(23, false)
	test(2, true)
}

func TestStorageBoxCheckYields(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" || os.Getenv("RESTIC_REPOSITORY") != "sftp:node1:data" {
		t.Skip("test-storage-box.sh")
	}
	ctx := t.Context()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	v := Repository{URL: "sftp:node1:checks/data", Node: "node1", PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Split: true}
	for _, part := range v.Repositories() {
		must(part.Command(ctx, "init").Run())
		cmd := part.Command(ctx, "backup", "--stdin", "--stdin-filename", "fixture")
		cmd.Stdin = strings.NewReader("test")
		must(cmd.Run())
	}
	lease, e := v.Maintenance()
	must(e)
	defer lease.Close()
	if other, e := v.Maintenance(); !errors.Is(e, ErrBusy) {
		if other != nil {
			other.Close()
		}
		t.Fatal(e)
	}
	lock, e := v.Lock(ctx)
	must(e)
	report := Integrity{Started: time.Now(), Status: "waiting"}
	must(report.advance(ctx, v))
	if report.Parts != [3]int{0, 1, 1} || report.Status == "ok" {
		t.Fatal(report)
	}
	must(lock.Close())
	for range checkParts {
		must(report.advance(ctx, v))
		for _, part := range v.Repositories() {
			lock, e = part.Lock(ctx)
			must(e)
			must(lock.Close())
		}
	}
	if report.Status != "ok" || report.At.IsZero() || report.Parts != [3]int{} {
		t.Fatal(report)
	}
}
