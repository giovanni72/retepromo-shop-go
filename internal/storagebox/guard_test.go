package storagebox

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

func TestStorageBoxInterrupted(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	v := Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	proc := v.Command(ctx, "backup", "--stdin", "--stdin-filename", "broken")
	w, e := proc.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	if e = proc.Start(); e != nil {
		t.Fatal(e)
	}
	defer proc.Process.Kill()
	if _, e = w.Write([]byte("interrupted")); e != nil {
		t.Fatal(e)
	}
	for {
		raw, e := v.Command(ctx, "list", "locks", "--no-lock").Output()
		if e != nil {
			t.Fatal(e)
		}
		if len(raw) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if f, e := v.Acquire(ctx); !errors.Is(e, ErrBusy) {
		if f != nil {
			f.Close()
		}
		t.Fatalf("lock attivo: %v", e)
	}
	if e = proc.Process.Kill(); e != nil {
		t.Fatal(e)
	}
	_ = proc.Wait()
	id, _, e := v.Save(ctx, "lab", "media", Media, func(w io.Writer) error { return tar.NewWriter(w).Close() })
	if e != nil || !ID.MatchString(id) {
		t.Fatal(id, e)
	}
	if e = v.Command(ctx, "check").Run(); e != nil {
		t.Fatal(e)
	}
}
func TestDiagnosticPrivacy(t *testing.T) {
	err := failure{"scrittura", errors.Join(errors.New("sftp:private"), context.DeadlineExceeded)}
	if Diagnostic(err) != "scrittura · tempo esaurito" {
		t.Fatal("diagnosi")
	}
}
