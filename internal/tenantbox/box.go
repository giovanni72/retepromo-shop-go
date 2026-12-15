// Package tenantbox confines managed shop executables. Development without
// a Linux user manager must be explicitly selected by the central process.
package tenantbox

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type Limits struct {
	MemoryMiB, CPUs int
}

type Files struct {
	Read, Write             []string
	Work, Registry, Modules string
	ModuleDirs              []string
}

// Wrap preserves the original pipes. No key, token or password is put in argv.
func (l Limits) Wrap(cmd *exec.Cmd, files Files) error {
	if l == (Limits{}) {
		return nil
	}
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtime.GOOS != "linux" || !filepath.IsAbs(runtimeDir) || l.MemoryMiB < 32 || l.CPUs < 1 || cmd.Env == nil {
		return errors.New("isolamento Linux non disponibile")
	}
	for _, tool := range []string{"/usr/bin/systemd-run", "/usr/bin/bwrap"} {
		if _, err := os.Stat(tool); err != nil {
			return err
		}
	}
	args := []string{"/usr/bin/systemd-run", "--user", "--scope", "--quiet", "--collect",
		"-p", fmt.Sprintf("MemoryMax=%dM", l.MemoryMiB), "-p", "MemorySwapMax=0", "-p", fmt.Sprintf("CPUQuota=%d%%", l.CPUs*100), "-p", "TasksMax=256",
		"/usr/bin/bwrap", "--die-with-parent", "--new-session", "--unshare-user", "--uid", "65534", "--gid", "65534", "--disable-userns", "--unshare-pid", "--unshare-ipc", "--unshare-uts", "--unshare-cgroup", "--cap-drop", "ALL",
		"--unsetenv", "XDG_RUNTIME_DIR", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp"}
	for _, p := range []string{"/etc/hosts", "/etc/resolv.conf", "/etc/nsswitch.conf", "/etc/ssl/certs", "/usr/share/zoneinfo", "/etc/localtime"} {
		if _, err := os.Stat(p); err == nil {
			args = append(args, "--ro-bind", p, p)
		}
	}
	if files.Modules != "" {
		args = append(args, "--perms", "0700", "--dir", files.Modules, "--ro-bind", files.Registry, filepath.Join(files.Modules, "registry.json"))
		for _, dir := range files.ModuleDirs {
			args = append(args, "--perms", "0700", "--dir", dir)
		}
	}
	for _, mount := range []struct {
		flag  string
		paths []string
	}{{"--ro-bind", files.Read}, {"--bind", files.Write}} {
		for _, p := range mount.paths {
			if !filepath.IsAbs(p) || filepath.Clean(p) != p || p == "/" || strings.ContainsAny(p, "\n\r") {
				return errors.New("percorso sandbox non valido")
			}
			info, err := os.Lstat(p)
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return errors.New("collegamento non ammesso nella sandbox")
			}
			args = append(args, mount.flag, p, p)
		}
	}
	if files.Work == "" {
		files.Work = "/"
	}
	args = append(args, "--chdir", files.Work, "--ro-bind", cmd.Path, "/runtime", "--", "/runtime")
	cmd.Dir = "/"
	cmd.Env = append(cmd.Env, "XDG_RUNTIME_DIR="+runtimeDir)
	cmd.Path = args[0]
	cmd.Args = append(args, cmd.Args[1:]...)
	return nil
}
