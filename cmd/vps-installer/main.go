// This user service never accepts arbitrary commands from the web application.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/internal/storagebox"
	"app/internal/vps"
	"golang.org/x/crypto/ssh"
)

var login = regexp.MustCompile("^[a-z_][a-z0-9_-]{0,30}$")

func allowed(r vps.Request) bool {
	a, e := netip.ParseAddr(r.IP)
	if e != nil || !a.Is4() || !a.IsGlobalUnicast() || a.String() != r.IP || r.Port < 1 || r.Port > 65535 || !login.MatchString(r.User) {
		return false
	}
	for _, cidr := range strings.Split(os.Getenv("VPS_TARGETS"), ",") {
		if p, e := netip.ParsePrefix(cidr); e == nil && p.Contains(a) {
			return true
		}
	}
	return false
}
func connect(r vps.Request) (*ssh.Client, string, error) {
	addr := net.JoinHostPort(r.IP, strconv.Itoa(r.Port))
	raw, e := net.DialTimeout("tcp", addr, 5*time.Second)
	if e != nil {
		return nil, "", e
	}
	raw.SetDeadline(time.Now().Add(15 * time.Second))
	var fp string
	config := ssh.ClientConfig{HostKeyAlgorithms: []string{ssh.KeyAlgoED25519}, User: r.User, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fp = ssh.FingerprintSHA256(key)
		if r.Action == "identify" || fp != r.Fingerprint {
			return errors.New("host")
		}
		return nil
	}}
	if r.Action != "identify" {
		if r.Secret == "@profile" {
			if os.Getenv("VPS_BOOTSTRAP_KEY") == "" || !matchesProfile(r, addr) {
				raw.Close()
				return nil, "", errors.New("profile")
			}
			b, err := os.ReadFile(os.Getenv("VPS_BOOTSTRAP_KEY"))
			if err != nil {
				raw.Close()
				return nil, "", err
			}
			signer, err := ssh.ParsePrivateKey(b)
			if err != nil {
				raw.Close()
				return nil, "", err
			}
			config.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
		} else if strings.HasPrefix(r.Secret, "-----BEGIN") {
			key, err := ssh.ParsePrivateKey([]byte(r.Secret))
			if err != nil {
				raw.Close()
				return nil, "", err
			}
			config.Auth = []ssh.AuthMethod{ssh.PublicKeys(key)}
		} else {
			config.Auth = []ssh.AuthMethod{ssh.Password(r.Secret)}
		}
	}
	conn, ch, req, e := ssh.NewClientConn(raw, addr, &config)
	if e != nil {
		raw.Close()
		return nil, fp, e
	}
	raw.SetDeadline(time.Now().Add(25 * time.Minute))
	return ssh.NewClient(conn, ch, req), fp, nil
}
func run(c *ssh.Client, user, script string, input io.Reader) (string, error) {
	session, err := c.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	session.Stdin = input
	prefix := ""
	if user != "root" {
		prefix = "sudo -n "
	}
	var out commandOutput
	session.Stdout = &out
	err = session.Run(prefix + "bash -euo pipefail -c '" + strings.ReplaceAll(script, "'", "'\\''") + "'")
	if out.overflow {
		return "", errors.New("SSH response too large")
	}
	return strings.TrimSpace(out.String()), err
}

// Drain stdout even after the limit so the remote process can terminate.
type commandOutput struct {
	strings.Builder
	overflow bool
}

func (o *commandOutput) Write(p []byte) (int, error) {
	if o.Len()+len(p) > 1<<20 {
		o.overflow = true
	}
	if o.overflow {
		return len(p), nil
	}
	return o.Builder.Write(p)
}

const inspect = `
test "$(id -u)" = 0
. /etc/os-release
test "$ID:$VERSION_ID" = ubuntu:24.04
test "$(ps -p 1 -o comm=)" = systemd
test "$(df -Pm / | awk 'END{print $4}')" -ge 4096
test -e /sys/fs/cgroup/cgroup.controllers
test ! -e /opt/retepromo
! id retepromo >/dev/null 2>&1 || exit 1
test -z "$(ss -Hlnt '( sport = :80 or sport = :443 or sport = :5432 or sport = :18444 or sport = :18081 or sport = :13714 )')"
test ! -e /etc/postgresql
test ! -e /etc/nginx
printf '%s · %s · %s CPU · %s MiB RAM · %s GiB' "$PRETTY_NAME" "$(dpkg --print-architecture)" "$(nproc)" "$(awk '/MemTotal/{print int($2/1024)}' /proc/meminfo)" "$(df -BG /|awk 'END{print $4+0}')"
`

func handle(r vps.Request) vps.Result {
	if r.StoragePassword != "" && (r.Action != "install" || r.Storage == nil || r.Confirm != "" || !storagebox.ValidPassword(r.StoragePassword)) {
		return vps.Result{Error: "storage"}
	}
	if r.Action == "lost" || r.Action == "cancel" {
		return jobs.abandon(r)
	}
	if r.Action == "pause" {
		return jobs.pauseAfterStep(r.Confirm)
	}
	if r.Action == "status" {
		return jobs.list()
	}
	if r.Action != "identify" && r.Action != "inspect" && r.Action != "install" && r.Action != "retire" {
		return vps.Result{Error: "invalid"}
	}
	if r.Action == "install" && r.Storage != nil && (os.Getenv("VPS_VAULTS") != "" || !r.Storage.CheckRecipient(context.Background())) {
		return vps.Result{Error: "storage"}
	}
	if !allowed(r) {
		return vps.Result{Error: "target"}
	}
	if r.Action != "identify" && (r.Secret == "" || r.Fingerprint == "") {
		return vps.Result{Error: "auth"}
	}
	c, fp, e := connect(r)
	if r.Action == "identify" && fp != "" {
		return vps.Result{Fingerprint: fp}
	}
	if e != nil {
		return vps.Result{Error: "auth"}
	}
	if r.Action == "install" || r.Action == "retire" {
		return jobs.start(c, r)
	}
	defer c.Close()

	info, e := run(c, r.User, inspect, nil)
	if e != nil {
		return vps.Result{Error: "check"}
	}
	return vps.Result{Info: info}
}
func serve(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(35 * time.Second))
	var r vps.Request
	if json.NewDecoder(io.LimitReader(c, 32768)).Decode(&r) == nil {
		json.NewEncoder(c).Encode(handle(r))
	}
}
func main() {
	if len(os.Args) == 3 && os.Args[1] == "--renew" {
		if err := jobs.load("state"); err != nil {
			panic(err)
		}
		j := jobs.jobs[os.Args[2]]
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if j.State != "done" || j.ID != alias(j.Fingerprint) || renew(ctx, j) != nil {
			panic("renewal refused")
		}
		return
	}
	path := os.Getenv("VPS_INSTALLER_SOCKET")
	dir := os.Getenv("VPS_PROFILES")
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, " \n\t%") || os.MkdirAll(dir, 0700) != nil {
		panic("invalid profile directory")
	}
	if path == "" || os.Getenv("VPS_TARGETS") == "" {
		panic("missing installer configuration")
	}
	if e := jobs.load("state"); e != nil {
		panic(e)
	}
	l, e := net.Listen("unix", path)
	if e != nil {
		panic(e)
	}
	defer l.Close()
	if os.Getenv("VPS_BRIDGES") != "" {
		for _, j := range jobs.jobs {
			if j.State == "done" {
				_, addr, err := addresses(j)
				if err != nil || expose(j, addr+":18444") != nil {
					panic("cannot restore node socket")
				}
			}
		}
	}
	go monitor(context.Background())
	mode := os.FileMode(0600)
	if os.Getenv("VPS_BRIDGES") != "" {
		mode = 0660
	}
	if err := os.Chmod(path, mode); err != nil {
		panic(err)
	}
	for {
		c, e := l.Accept()
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return
		}
		go serve(c)
	}
}

func matchesProfile(r vps.Request, addr string) bool {
	return r.Fingerprint != "" && os.Getenv("VPS_BOOTSTRAP_PIN") == r.Fingerprint && os.Getenv("VPS_BOOTSTRAP_TARGET") == r.User+"@"+addr
}
