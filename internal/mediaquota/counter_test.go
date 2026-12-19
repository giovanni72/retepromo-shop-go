package mediaquota

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func lockedMedia(t testing.TB) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "media")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Init(t.Context(), root, 1); err != nil {
		t.Fatal(err)
	}
	lock, err := Lock(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close() })
	return root
}

func TestCounterTracksDeltasWithoutRefreshingScan(t *testing.T) {
	root := lockedMedia(t)
	ctx := t.Context()
	file := filepath.Join(root, "original")
	change := func(delta int64, size int) {
		t.Helper()
		err := Apply(ctx, root, 100, delta, func() error {
			if size == 0 {
				return os.Remove(file)
			}
			return os.WriteFile(file, make([]byte, size), 0600)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	change(70, 70)
	first, ok := cached(root)
	if !ok || first.bytes != 70 {
		t.Fatal(first, ok)
	}
	change(30, 100)
	if err := Apply(ctx, root, 100, 1, func() error { t.Fatal("over quota"); return nil }); !errors.Is(err, ErrFull) {
		t.Fatal(err)
	}
	change(-40, 60)
	change(-60, 0)
	last, ok := cached(root)
	if !ok || last.bytes != 0 || last.scanned != first.scanned {
		t.Fatal(first, last, ok)
	}
}

func TestCounterReconcilesAfterFailureCorruptionAndExpiry(t *testing.T) {
	root := lockedMedia(t)
	ctx := t.Context()
	file := filepath.Join(root, "data")
	put := func(size int) error { return os.WriteFile(file, make([]byte, size), 0600) }
	if err := Apply(ctx, root, 100, 10, func() error { return put(10) }); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("interrupted")
	err := Apply(ctx, root, 100, 90, func() error {
		if _, ok := cached(root); ok {
			t.Fatal("old count visible while mutating")
		}
		if err := put(80); err != nil {
			return err
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if err := Apply(ctx, root, 100, 21, func() error { t.Fatal("over quota"); return nil }); !errors.Is(err, ErrFull) {
			t.Fatal(err)
		}
		if c, ok := cached(root); !ok || c.bytes != 80 {
			t.Fatal(c, ok)
		}
	}
	check()
	if err := os.WriteFile(CounterPath(root), make([]byte, 28), 0600); err != nil {
		t.Fatal(err)
	}
	check()
	count{1, time.Now().Add(-2 * time.Hour).UnixNano()}.store(root)
	check()
	if err := put(30); err != nil {
		t.Fatal(err)
	}
	if n, err := Recount(ctx, root); err != nil || n != 30 {
		t.Fatal(n, err)
	}
	if c, ok := cached(root); !ok || c.bytes != 30 {
		t.Fatal(c, ok)
	}
}

func BenchmarkQuotaAccounting(b *testing.B) {
	for _, n := range []int{100, 10000} {
		root := lockedMedia(b)
		for i := range n {
			if err := os.WriteFile(filepath.Join(root, fmt.Sprint(i)), nil, 0600); err != nil {
				b.Fatal(err)
			}
		}
		b.Run(fmt.Sprintf("scan/%d", n), func(b *testing.B) {
			for b.Loop() {
				if _, err := Usage(b.Context(), root); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("incremental/%d", n), func(b *testing.B) {
			if _, err := Recount(b.Context(), root); err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if err := Apply(b.Context(), root, MaxMiB*MiB, 1, func() error { return nil }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
