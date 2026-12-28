package storagebox

import (
	"archive/tar"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Explicit opt-in only. Use a disposable Linux container and a new lab repository.
func TestLargeMediaRestore(t *testing.T) {
	var files int
	switch os.Getenv("RP_LAB_LARGE") {
	case "3GiB":
		files = 96
	case "32MiB":
		files = 1
	default:
		t.Skip("opt-in multi-GiB storage lab")
	}
	v := FromSettings(os.Getenv)
	if !strings.HasPrefix(v.URL, "sftp:rp-vault:rp-size-") || !privateTmpfs(v.Scratch) || v.Node != "size-lab" {
		t.Fatal("expected isolated lab repository and private tmpfs")
	}
	const fileSize = 32 << 20
	sums := make([][sha256.Size]byte, files)
	start := time.Now()
	id, size, err := v.Save(t.Context(), "@central", "media", Media, func(w io.Writer) error {
		a := tar.NewWriter(w)
		for i := range sums {
			name := fmt.Sprintf("media/%03d.bin", i)
			if err := a.WriteHeader(&tar.Header{Name: name, Mode: 0600, Size: fileSize}); err != nil {
				return err
			}
			sum := sha256.New()
			if _, err := io.CopyN(io.MultiWriter(a, sum), rand.Reader, fileSize); err != nil {
				return err
			}
			sums[i] = [sha256.Size]byte(sum.Sum(nil))
			if (i+1)%16 == 0 {
				t.Logf("%d MiB streamed in %s", (i+1)*32, time.Since(start))
			}
		}
		return a.Close()
	})
	if err != nil || size != int64(len(sums)*(fileSize+512)+1024) {
		t.Fatal("backup", size, err)
	}
	t.Logf("verified %s bytes=%d elapsed=%s", id, size, time.Since(start))
	target := filepath.Join(t.TempDir(), "restored")
	start = time.Now()
	if out, err := exec.CommandContext(t.Context(), "shop-recovery", "box", "--snapshot", id, "--source", Media, "--output", target).CombinedOutput(); err != nil {
		t.Fatalf("restore: %v %s", err, out)
	}
	t.Logf("restored in %s", time.Since(start))
	for i, want := range sums {
		f, err := os.Open(filepath.Join(target, fmt.Sprintf("media/%03d.bin", i)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.New()
		n, err := io.Copy(sum, f)
		if f.Close() != nil || err != nil || n != fileSize || [sha256.Size]byte(sum.Sum(nil)) != want {
			t.Fatalf("content mismatch at file %d", i)
		}
	}
	t.Logf("%d SHA-256 verified", len(sums))
}
