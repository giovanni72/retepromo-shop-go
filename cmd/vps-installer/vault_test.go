package main

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestStorageBoxProfile(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(nil)
	k, _ := ssh.NewPublicKey(pub)
	pin := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
	recipient := "age1" + strings.Repeat("q", 58)
	suffix := pin + " " + recipient
	global := "box.test 23 " + suffix
	for _, tc := range []struct {
		name, global, target, hostname, address, port, user string
	}{
		{"default", global, "u123-sub1", "box.test", "[box.test]:23", "23", "u123-sub1"},
		{"subaccount", global, "u123-sub2.your-storagebox.de u123-sub2\r\n", "u123-sub2.your-storagebox.de", "[u123-sub2.your-storagebox.de]:23", "23", "u123-sub2"},
		{"standard port", "box.test 22 " + suffix, "other.test node", "other.test", "other.test", "22", "node"},
		{"legacy", "", "old.test node " + suffix, "old.test", "old.test", "22", "node"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			profile, err := vaultTarget(tc.global, tc.target)
			config, got := profile.config, profile.recipient
			if err != nil || got != recipient || profile.pgHosts != tc.address+" "+pin+"\n" ||
				!strings.Contains(config, "HostName "+tc.hostname+"\n Port "+tc.port+"\n User "+tc.user+"\n") ||
				!strings.Contains(config, "'"+tc.address+" "+pin+"'") {
				t.Fatalf("unexpected SSH profile: %s %v", config, err)
			}
		})
	}
	for _, target := range []string{
		"", "a\nProxyCommand evil", "-x", "root@box", "node1\nnode2",
		"bad..host user", "-bad.test user", "bad-.test user", "host:22 user", "host user extra",
		"box.test bad@user", "box.test node " + suffix, strings.Repeat("x", 64) + ".test user",
	} {
		if _, err := vaultTarget(global, target); err == nil {
			t.Errorf("accepted invalid target %q", target)
		}
	}
	for _, g := range []string{"", " ", "bad..test 23 " + suffix, "box.test 0 " + suffix, "box.test 23 ssh-ed25519 invalid " + recipient} {
		if _, err := vaultTarget(g, "other.test user"); err == nil {
			t.Error("accepted override without a valid global profile")
		}
	}
}

func TestStorageBoxNodeHosts(t *testing.T) {
	box := os.Getenv("RP_LAB_BOX")
	if box == "" {
		t.Skip("scripts/test-storage-box.sh")
	}
	dir := os.Getenv("RP_LAB_DIR")
	if !filepath.IsAbs(dir) {
		t.Fatal("missing Storage Box lab directory")
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	host := strings.Fields(string(read("hosts")))
	for _, user := range []string{"node1", "node2"} {
		t.Run(user, func(t *testing.T) {
			connect := func(pin string) (string, error) {
				t.Helper()
				global := "unused.invalid 23 ssh-ed25519 " + pin + " age1" + strings.Repeat("q", 58)
				profile, err := vaultTarget(global, user+".box.test "+user)
				if err != nil {
					t.Fatal(err)
				}
				// Only the disposable client receives the generated SSH files.
				script := "umask 077\nread -r RESTIC_PASSWORD\nexport RESTIC_PASSWORD\n" + profile.config + `
sftp -b - rp-vault <<'SFTP'
put /etc/hostname installer-probe
get installer-probe /tmp/probe
rm installer-probe
SFTP
cmp /etc/hostname /tmp/probe
restic --no-cache -r sftp:rp-vault:data cat config >/dev/null
`
				cmd := exec.CommandContext(t.Context(), "docker", "run", "--rm", "-i", "--network", "container:"+box, "--entrypoint", "sh", "rp-storage-lab:local", "-ec", script)
				cmd.Stdin = bytes.NewReader(append(read(user+".pass"), read(user)...))
				out, err := cmd.CombinedOutput()
				return string(out), err
			}
			if out, err := connect(host[2]); err != nil {
				t.Fatalf("SFTP/Restic: %v %s", err, out)
			}
			wrongPin := strings.Fields(string(read(user + ".pub")))[1]
			if out, err := connect(wrongPin); err == nil || !strings.Contains(out, "Host key verification failed") {
				t.Fatalf("expected rejection of a different host key: %v %s", err, out)
			}
		})
	}
}

func TestStorageBoxPinnedPostgresHosts(t *testing.T) {
	const publicHost = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIICf9svRenC/PLKIL9nk6K/pxQgoiFC41wTNvoIncOxs"
	global := "unused.test 23 " + publicHost + " age1" + strings.Repeat("q", 58)
	for _, tc := range []struct {
		host  string
		count int
	}{
		{"u123-sub2.your-storagebox.de", 3},
		{"u123-sub2.your-storagebox.de.example.org", 1},
		{"box.test", 1},
	} {
		p, err := vaultTarget(global, tc.host+" user")
		if err != nil || strings.Count(p.pgHosts, "\n") != tc.count {
			t.Fatal(tc.host, err, p.pgHosts)
		}
		want := []string{hetznerEd25519, "SHA256:oDHZqKXnoMtgvPBjjC57pcuFez28roaEuFcfwyg8O5c", "SHA256:EMlfI8GsRIfpVkoW1H2u0zYVpFGKkIMKHFZIRkf2ioI"}
		for i, line := range strings.Split(strings.TrimSpace(p.pgHosts), "\n") {
			_, hosts, key, _, _, err := ssh.ParseKnownHosts([]byte(line))
			if err != nil || len(hosts) != 1 || hosts[0] != "["+tc.host+"]:23" || ssh.FingerprintSHA256(key) != want[i] {
				t.Fatal("invalid pgBackRest host key", line, err)
			}
		}
	}
}

func TestStorageBoxScratchConfig(t *testing.T) {
	for _, tc := range []struct{ size, swap, prefix string }{
		{"", "", "size=128\noptions=noswap,"},
		{"64", "false", "size=64\noptions=noswap,"},
		{"1024", "true", "size=1024\noptions=noexec,"},
		{"0", "", ""}, {"63", "", ""}, {"1025", "", ""}, {"4M", "", ""},
		{"128\necho", "", ""}, {"128", "yes", ""},
	} {
		s, err := vaultSetup(tc.size, tc.swap)
		if (tc.prefix == "") != (err != nil) || !strings.HasPrefix(s, tc.prefix) {
			t.Fatal(tc, err)
		}
	}
}
