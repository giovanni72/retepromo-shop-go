package storagebox

import (
	"archive/tar"
	"context"
	"crypto/rand"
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

func TestStorageBoxReadDuringPromotion(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	ctx, stop := context.WithTimeout(t.Context(), time.Minute)
	defer stop()
	v := Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
	save := func(c context.Context) (string, error) {
		id, _, e := v.Save(c, "shop_test", "media", Media, func(w io.Writer) error {
			ar := tar.NewWriter(w)
			if e := AddBytes(ar, "media/image", make([]byte, 1<<20)); e != nil {
				return e
			}
			return ar.Close()
		})
		return id, e
	}
	first, e := save(ctx)
	if e != nil {
		t.Fatal(e)
	}
	read := func(c context.Context) error {
		return v.Read(c, first, Media, func(r io.Reader) error { return Verify(c, Media, r) })
	}
	done := make(chan error, 1)
	second, e := save(WithProgress(ctx, func(stage string) {
		if stage != "conferma snapshot" {
			return
		}
		short, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
		defer cancel()
		if err := read(short); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected lock wait, got %v", err)
		}
		go func() { done <- read(ctx) }()
		select {
		case err := <-done:
			t.Fatalf("read entered during promotion: %v", err)
		case <-time.After(300 * time.Millisecond):
		}
	}))
	if e != nil || !ID.MatchString(second) {
		t.Fatal(second, e)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestStorageBoxProbeWithoutLock(t *testing.T) {
	if os.Getenv("RP_LAB_BOX") == "" || os.Getenv("RESTIC_REPOSITORY") != "sftp:node1:data" {
		t.Skip("scripts/test-storage-box.sh")
	}
	ctx, stop := context.WithTimeout(t.Context(), 2*time.Minute)
	defer stop()
	v := Repository{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}
	random := make([]byte, 256<<10)
	if _, e := rand.Read(random); e != nil {
		t.Fatal(e)
	}
	if _, _, e := v.Save(ctx, "lab", "media", Media, func(w io.Writer) error {
		ar := tar.NewWriter(w)
		if e := AddBytes(ar, "media/image", random); e != nil {
			return e
		}
		return ar.Close()
	}); e != nil {
		t.Fatal(e)
	}

	// Throttle a full check so that its exclusive lock outlives the probe.
	slow := v
	slow.Bandwidth = 16
	check := slow.Command(ctx, "check", "--read-data")
	if e := check.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		_ = check.Process.Signal(os.Interrupt)
		_ = check.Wait()
	}()
	locks := func() string {
		raw, e := v.Command(ctx, "list", "locks", "--no-lock").Output()
		if e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	held := locks()
	for ; held == ""; held = locks() {
		time.Sleep(50 * time.Millisecond)
	}
	if e := v.Probe(ctx); e != nil {
		t.Fatal("false alarm during the integrity check", e)
	}
	if locks() != held {
		t.Fatal("the check ended early or the probe changed the locks")
	}
	missing := v
	missing.URL = "sftp:node1:absent"
	if missing.Probe(ctx) == nil {
		t.Fatal("missing repository reported online")
	}
}
