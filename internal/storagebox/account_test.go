package storagebox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestAccountBoundaries(t *testing.T) {
	a := Account{"u123-sub4", "u123-sub4.your-storagebox.de", "age1" + strings.Repeat("a", 58)}
	if !(Action{Operation: "prepare", Account: a}).Valid() {
		t.Fatal("valid shape")
	}
	for _, host := range []string{"127.0.0.1", "u123.your-storagebox.de", "u123-sub5.your-storagebox.de", a.Host + ".example.net", a.Host + "\nProxyCommand echo"} {
		bad := a
		bad.Host = host
		if bad.Valid() {
			t.Fatal(host)
		}
	}
	for _, user := range []string{"u123", "../etc", "u123-sub4\n", "u123-sub4:x"} {
		bad := a
		bad.User = user
		bad.Host = user + ".your-storagebox.de"
		if bad.Valid() {
			t.Fatal(user)
		}
	}
	for _, bad := range []Action{{Operation: "prepare"}, {Operation: "test", ID: "../settings"}, {Operation: "activate", ID: randomID(), Account: a}, {Operation: "delete", ID: randomID()}} {
		if bad.Valid() {
			t.Fatal(bad)
		}
	}
	k, _, _, _, e := ssh.ParseAuthorizedKey([]byte(HetznerHostKey))
	if e != nil || ssh.FingerprintSHA256(k) != "SHA256:XqONwb1S0zuj5A1CDxpOSuD2hnAArV1A3wKY7Z3sdgM" || !ValidPublicKey(HetznerHostKey) || ValidPublicKey(HetznerHostKey+"\nprivate") {
		t.Fatal("host pin")
	}
}
func TestAccountRejectsDamagedSettings(t *testing.T) {
	m := Manager{t.TempDir(), "local"}
	if p, _, e := m.Active(); e != nil || p != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(m.dir(), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(m.dir("managed"), []byte(randomID()), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := m.Active(); e == nil {
		t.Fatal("missing settings")
	}
	if e := os.WriteFile(m.dir("settings"), []byte("SHOPS_BOX_PROFILE=../other"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := m.Active(); e == nil {
		t.Fatal("profile escape")
	}
	if s := m.Apply(t.Context(), Action{Operation: "discard", ID: randomID()}); s.Error != "profile" {
		t.Fatal(s)
	}
}
func TestAccountSSHConfig(t *testing.T) {
	dir := t.TempDir()
	v := Repository{URL: "sftp:rp-vault:data", Node: "local", SSHConfig: filepath.Join(dir, "ssh.conf"), PasswordFile: filepath.Join(dir, "pass")}
	for _, path := range []string{v.PasswordFile, v.SSHConfig} {
		if e := os.WriteFile(path, []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if !v.Valid() || !strings.Contains(strings.Join(v.Command(t.Context(), "check").Args, " "), "ssh -F "+v.SSHConfig+" -s rp-vault sftp") {
		t.Fatal("missing SSH isolation")
	}
	v.SSHConfig += " -oProxyCommand=bad"
	if v.Valid() || v.Command(t.Context(), "check").Err == nil {
		t.Fatal("invalid SSH path")
	}
}
