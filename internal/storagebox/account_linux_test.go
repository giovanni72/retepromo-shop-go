package storagebox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// Opt-in only. Run in an isolated Linux lab with synthetic files and a dedicated
// preauthorised identity. RP_ACCOUNT_LAB_INSTALL explicitly enables real key enrollment.
func TestHetznerAccountRoundTrip(t *testing.T) {
	user := os.Getenv("RP_ACCOUNT_LAB_USER")
	if user == "" {
		t.Skip("requires a dedicated Hetzner lab subaccount")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	home := t.TempDir()
	m := Manager{home, "lab-" + randomID()}
	for _, name := range []string{"store.env", "shops.env"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("LAB="+randomID()+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	recovery := filepath.Join(home, "offline")
	if err := exec.Command("age-keygen", "-o", recovery).Run(); err != nil {
		t.Fatal(err)
	}
	pub, e := exec.Command("age-keygen", "-y", recovery).Output()
	if e != nil {
		t.Fatal(e)
	}
	a := Account{user, user + ".your-storagebox.de", strings.TrimSpace(string(pub))}
	apply := func(op, id string) AccountStatus {
		t.Helper()
		q := Action{Operation: op, ID: id}
		if op == "prepare" {
			q.Account = a
		}
		s := m.Apply(ctx, q)
		if s.Error != "" {
			t.Fatal(op, s.Error)
		}
		return s
	}
	p := apply("prepare", "").Pending
	if p == nil || !strings.HasPrefix(p.PublicKey, "ssh-ed25519 ") || apply("prepare", "").Pending.ID != p.ID {
		t.Fatal("preparation")
	}
	t.Log("directory", p.Folder)
	if s := m.Apply(ctx, Action{Operation: "activate", ID: p.ID}); s.Error != "expired" {
		t.Fatal("premature activation")
	}
	if s := m.Apply(ctx, Action{Operation: "test", ID: p.ID}); s.Error != "sftp" {
		t.Fatal("unapproved identity")
	}
	if mode := os.Getenv("RP_ACCOUNT_LAB_INSTALL"); mode != "" {
		host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(HetznerHostKey))
		if err != nil {
			t.Fatal(err)
		}
		t.Log("temporary public key", p.PublicKey)
		var auth ssh.AuthMethod
		switch mode {
		case "key":
			raw, err := os.ReadFile(os.Getenv("RP_ACCOUNT_LAB_IDENTITY"))
			if err != nil {
				t.Fatal(err)
			}
			signer, err := ssh.ParsePrivateKey(raw)
			if err != nil {
				t.Fatal(err)
			}
			auth = ssh.PublicKeys(signer)
		case "password":
			secret, err := bufio.NewReader(os.Stdin).ReadString('\n')
			if err != nil {
				t.Fatal("missing password on stdin")
			}
			if Authorize(ctx, a, p.PublicKey, strings.TrimSuffix(secret, "\n")) != nil {
				t.Fatal("password authorization")
			}
		default:
			t.Fatal("unknown lab enrollment mode")
		}
		if auth != nil {
			for range 2 {
				if installKey(ctx, a.Host+":23", a.User, p.PublicKey, host, auth) != nil {
					t.Fatal("install-ssh-key")
				}
			}
		}
		t.Log("authorization OK")
	} else {
		key, err := os.ReadFile(os.Getenv("RP_ACCOUNT_LAB_IDENTITY"))
		if err != nil {
			t.Fatal(err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		if replaceFile(m.dir(p.ID, "identity"), key) != nil {
			t.Fatal("identity")
		}
		p.PublicKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
		if err = m.save(p); err != nil {
			t.Fatal(err)
		}
	}
	if apply("test", p.ID).Pending.Tested == nil {
		t.Fatal("SFTP")
	}
	t.Log("SFTP read and write OK")
	s := apply("activate", p.ID)
	if s.Pending != nil || s.Active == nil {
		t.Fatal("activation")
	}
	raw, _ := json.Marshal(s)
	if bytes.Contains(raw, []byte("PRIVATE")) || bytes.Contains(raw, []byte(home)) {
		t.Fatal("secret in response")
	}
	active, v, err := m.Active()
	if err != nil || active == nil || active.Snapshot != s.Active.Snapshot {
		t.Fatal("reload", err)
	}
	t.Log("verified snapshot", active.Snapshot)
	if err = v.Command(ctx, "check", "--read-data").Run(); err != nil {
		t.Fatal("restic check", err)
	}
	out := filepath.Join(home, "restored")
	cmd := exec.CommandContext(ctx, "shop-recovery", "box", "--snapshot", active.Snapshot, "--source", Media, "--output", out)
	cmd.Env = append(os.Environ(), "SHOPS_RESTIC_REPOSITORY="+v.URL, "SHOPS_RESTIC_SSH_CONFIG="+v.SSHConfig, "SHOPS_RESTIC_PASSWORD_FILE="+v.PasswordFile, "SHOPS_RESTIC_TMPDIR="+v.Scratch, "SHOPS_BACKUP_NODE="+v.Node)
	if e = cmd.Run(); e != nil {
		t.Fatal("restore", e)
	}
	for _, name := range []string{"store.env", "shops.env"} {
		before, e := os.ReadFile(filepath.Join(home, name))
		after, f := os.ReadFile(filepath.Join(out, name))
		if e != nil || f != nil || !bytes.Equal(before, after) {
			t.Fatal(name)
		}
	}
	tarball, err := exec.Command("age", "-d", "-i", recovery, m.dir(p.ID, "recovery.age")).Output()
	pw, e := os.ReadFile(v.PasswordFile)
	if err != nil || e != nil || !bytes.Contains(tarball, pw) {
		t.Fatal("escrow")
	}
	next := apply("prepare", "").Pending
	if next.PublicKey == active.PublicKey || next.Folder != active.Folder {
		t.Fatal("rotation")
	}
	if r := m.Apply(ctx, Action{Operation: "test", ID: next.ID}); r.Error != "sftp" {
		t.Fatal("unapproved replacement")
	}
	if apply("discard", next.ID).Active.ID != active.ID {
		t.Fatal("lost active account")
	}
	apply("test", active.ID)
	t.Log("restore, escrow and failed rotation isolation OK")
	if m.Apply(ctx, Action{Operation: "disconnect", ID: next.ID}).Error != "stale" {
		t.Fatal("stale disconnect")
	}
	detached := apply("disconnect", active.ID)
	if detached.Active != nil || detached.Disconnected == nil || detached.Disconnected.ID != active.ID {
		t.Fatal("disconnect")
	}
	if _, err := os.Stat(m.dir(active.ID, "identity")); !os.IsNotExist(err) {
		t.Fatal("identity retained")
	}
	if p, v, e := m.Active(); e != nil || p != nil || !v.Disconnected() || v.Valid() || v.URL == "" {
		t.Fatal("local fallback")
	}
	retry := apply("prepare", "").Pending
	if retry.Folder != active.Folder {
		t.Fatal("lost repository")
	}
	if os.Getenv("RP_ACCOUNT_LAB_IDENTITY") == "" {
		return
	}
	key, err := os.ReadFile(os.Getenv("RP_ACCOUNT_LAB_IDENTITY"))
	if err != nil || replaceFile(m.dir(retry.ID, "identity"), key) != nil {
		t.Fatal("lab identity")
	}
	apply("test", retry.ID)
	connected := apply("activate", retry.ID)
	if connected.Active == nil || connected.Active.RepositoryID != active.RepositoryID || connected.Disconnected != nil {
		t.Fatal("repository changed")
	}
	_, again, e := m.Active()
	if e != nil || again.Command(ctx, "cat", "snapshot", active.Snapshot).Run() != nil {
		t.Fatal("original snapshot missing")
	}
	t.Log("disconnect, reconnect and original snapshot OK")
}
