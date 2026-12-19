package tenantbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/internal/mediaquota"
)

func TestShopSandbox(t *testing.T) {
	if marker := os.Getenv("BOX_MARKER"); marker != "" {
		if os.Getuid() != 65534 || os.Getenv("XDG_RUNTIME_DIR") != "" {
			t.Fatal("identità non isolata")
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatal("directory esterna visibile")
		}
		if _, err := os.Stat("/proc/" + os.Getenv("HOST_PID")); !os.IsNotExist(err) {
			t.Fatal("processo esterno visibile")
		}
		if err := os.WriteFile(os.Getenv("READ_FILE"), []byte("changed"), 0600); err == nil {
			t.Fatal("scrittura esterna consentita")
		}
		path := os.Getenv("WRITE_DIR")
		lock, err := mediaquota.Lock(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		if limit, err := mediaquota.Limit(lock); err != nil || limit != mediaquota.MiB {
			t.Fatal(limit, err)
		}
		if err := mediaquota.Apply(t.Context(), path, mediaquota.MiB, 2, func() error { return os.WriteFile(filepath.Join(path, "ready"), []byte("ok"), 0600) }); err != nil {
			t.Fatal(err)
		}
		if mediaquota.Set(lock, 0) == nil {
			t.Fatal("quota modificabile dal negozio")
		}
		for i := 0; i < 200; i++ {
			if _, err := os.Stat(filepath.Join(path, "done")); err == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("timeout")
	}
	if os.Getenv("TEST_LINUX_ISOLATION") != "1" {
		t.Skip("richiede systemd utente e bubblewrap")
	}
	root := t.TempDir()
	file := func(name string) string {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	marker, read, write := file("marker"), file("read"), filepath.Join(root, "media")
	if err := os.Mkdir(write, 0700); err != nil {
		t.Fatal(err)
	}
	if err := mediaquota.Init(t.Context(), write, 1); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestShopSandbox$")
	cmd.Env = []string{"BOX_MARKER=" + marker, "READ_FILE=" + read, "WRITE_DIR=" + write, fmt.Sprintf("HOST_PID=%d", os.Getpid())}
	cmd.Stderr, cmd.Stdout = os.Stderr, os.Stdout
	if err := (Limits{MemoryMiB: 128, CPUs: 1}).Wrap(cmd, Files{Read: []string{read, mediaquota.Directory(write)}, Write: []string{write, mediaquota.CounterPath(write)}}); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	for i := 0; i < 120; i++ {
		if _, err := os.Stat(filepath.Join(write, "ready")); err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	group := strings.TrimPrefix(strings.TrimSpace(string(data)), "0::")
	for name, want := range map[string]string{"memory.max": "134217728", "memory.swap.max": "0", "cpu.max": "100000 100000", "pids.max": "256"} {
		value, err := os.ReadFile(filepath.Join("/sys/fs/cgroup", group, name))
		if err != nil || strings.TrimSpace(string(value)) != want {
			t.Fatalf("%s=%s %v", name, value, err)
		}
	}
	if err := os.WriteFile(filepath.Join(write, "done"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
