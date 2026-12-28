package storagebox

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"app/internal/diskatomic"
	"github.com/joho/godotenv"
	"golang.org/x/crypto/ssh"
)

// Hetzner Storage Box, port 23. Pin verified against the provider fingerprint.
const HetznerHostKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIICf9svRenC/PLKIL9nk6K/pxQgoiFC41wTNvoIncOxs"
const Scratch = "/run/rpbackup"

var (
	subaccount = regexp.MustCompile(`^u[0-9]{1,12}-sub[0-9]{1,8}$`)
	recipient  = regexp.MustCompile(`^age1[023456789acdefghjklmnpqrstuvwxyz]{58}$`)
	safePath   = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)
	profileID  = regexp.MustCompile(`^[a-f0-9]{24}$`)
)

type Account struct {
	User      string `json:"user"`
	Host      string `json:"host"`
	Recipient string `json:"recipient"`
}

func ValidRecipient(s string) bool { return recipient.MatchString(s) }

func (a Account) Valid() bool {
	return subaccount.MatchString(a.User) && a.Host == a.User+".your-storagebox.de" && ValidRecipient(a.Recipient)
}

func (a Account) CheckRecipient(ctx context.Context) bool {
	if !a.Valid() {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "age", "-r", a.Recipient).Run() == nil
}

type Action struct {
	Operation string  `json:"operation"`
	ID        string  `json:"id"`
	Account   Account `json:"account"`
}

func (a Action) Valid() bool {
	switch a.Operation {
	case "prepare":
		return a.Account.Valid() && a.ID == ""
	case "replace":
		return a.Account.Valid() && profileID.MatchString(a.ID)
	case "test", "activate", "discard", "disconnect":
		return profileID.MatchString(a.ID) && a.Account == (Account{})
	}
	return false
}

type Profile struct {
	Account
	ID           string     `json:"id"`
	PublicKey    string     `json:"publicKey"`
	Folder       string     `json:"folder"`
	Tested       *time.Time `json:"tested,omitempty"`
	Activated    *time.Time `json:"activated,omitempty"`
	Snapshot     string     `json:"snapshot,omitempty"`
	DatabaseID   string     `json:"databaseID,omitempty"`
	RegistryID   string     `json:"registryID,omitempty"`
	RepositoryID string     `json:"repositoryID,omitempty"`
	Receipt      string     `json:"receipt,omitempty"`
}

type AccountStatus struct {
	Disconnected *Profile `json:"disconnected,omitempty"`
	Active       *Profile `json:"active,omitempty"`
	Pending      *Profile `json:"pending,omitempty"`
	Error        string   `json:"error,omitempty"`
}

// Only the service environment supplies the home and node ID.
type Manager struct{ Home, Node string }

func (m Manager) dir(parts ...string) string {
	return filepath.Join(append([]string{m.Home, "vault"}, parts...)...)
}
func (m Manager) valid() bool {
	return alias.MatchString(m.Node) && safePath.MatchString(m.Home) && filepath.Clean(m.Home) == m.Home && m.Home != "/"
}
func (m Manager) repo(p *Profile) Repository {
	return Repository{Split: p.DatabaseID != "", URL: "sftp:rp-vault:" + p.Folder + "/data", PasswordFile: m.dir("password"), Node: m.Node, Scratch: Scratch, SSHConfig: m.dir(p.ID, "ssh.conf")}
}
func ValidPublicKey(public string) bool {
	key, _, _, rest, err := ssh.ParseAuthorizedKey([]byte(public))
	return err == nil && key.Type() == ssh.KeyAlgoED25519 && len(rest) == 0 && strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))) == public
}

func (m Manager) profile(id string) (*Profile, error) {
	if !profileID.MatchString(id) {
		return nil, ErrBackup
	}
	var p Profile
	raw, err := os.ReadFile(m.dir(id, "profile.json"))
	if err != nil || json.Unmarshal(raw, &p) != nil || p.ID != id || !p.Account.Valid() || !ValidPublicKey(p.PublicKey) {
		return nil, ErrBackup
	}
	if (p.DatabaseID != "" || p.RegistryID != "") && (!ID.MatchString(p.DatabaseID) || !ID.MatchString(p.RegistryID) || p.DatabaseID == p.RegistryID || p.DatabaseID == p.RepositoryID || p.RegistryID == p.RepositoryID) {
		return nil, ErrBackup
	}
	tail, ok := strings.CutPrefix(p.Folder, "rp-"+m.Node+"-")
	if !ok || !profileID.MatchString(tail) {
		return nil, ErrBackup
	}
	return &p, nil
}

func (m Manager) Active() (*Profile, Repository, error) {
	if !m.valid() {
		return nil, Repository{}, ErrBackup
	}
	file := m.dir("settings")
	if info, err := os.Lstat(file); os.IsNotExist(err) {
		// An activated node must never silently resume local backups if settings disappear.
		if _, e := os.Lstat(m.dir("managed")); !os.IsNotExist(e) {
			return nil, Repository{}, ErrBackup
		}
		return nil, Repository{}, nil
	} else if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		return nil, Repository{}, ErrBackup
	}
	values, err := godotenv.Read(file)
	if err != nil {
		return nil, Repository{}, err
	}
	if id := values["SHOPS_BOX_DISCONNECTED"]; id != "" {
		p, e := m.profile(id)
		if len(values) != 1 || e != nil || p.Activated == nil || !ID.MatchString(p.RepositoryID) {
			return nil, Repository{}, ErrBackup
		}
		// An empty URL enables local backups. Keep a non-routable destination until reconnection.
		return nil, Repository{URL: disconnectedURL, Node: m.Node}, nil
	}
	p, err := m.profile(values["SHOPS_BOX_PROFILE"])
	if err != nil || p.Activated == nil || !ID.MatchString(p.RepositoryID) {
		return nil, Repository{}, ErrBackup
	}
	v := m.repo(p)
	if v != FromSettings(func(k string) string { return values[k] }) || !v.Valid() {
		return nil, Repository{}, ErrBackup
	}
	return p, v, nil
}

func (m Manager) Status() AccountStatus {
	active, v, err := m.Active()
	if err != nil {
		return AccountStatus{Error: "profile"}
	}
	state := AccountStatus{Active: active}
	if v.Disconnected() {
		values, err := godotenv.Read(m.dir("settings"))
		if err != nil {
			return AccountStatus{Error: "profile"}
		}
		state.Disconnected, err = m.profile(values["SHOPS_BOX_DISCONNECTED"])
		if err != nil {
			return AccountStatus{Error: "profile"}
		}
	}
	id, e := os.ReadFile(m.dir("pending"))
	if e == nil && (active == nil || active.ID != string(id)) {
		state.Pending, e = m.profile(string(id))
	}
	if e != nil && !os.IsNotExist(e) {
		state.Error = "profile"
	}
	if !privateTmpfs(Scratch) {
		state.Error = "scratch"
	}
	for _, cmd := range []string{"restic", "age", "ssh", "sftp"} {
		if _, e := exec.LookPath(cmd); e != nil {
			state.Error = "tools"
		}
	}
	return state
}

func replaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".save-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if errors.Join(e, f.Sync(), f.Close()) != nil {
		return ErrBackup
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	return diskatomic.SyncDir(dir)
}
func (m Manager) save(p *Profile) error {
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	return replaceFile(m.dir(p.ID, "profile.json"), b)
}

func randomID() string {
	var b [12]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (m Manager) prepare(ctx context.Context, a Account, active *Profile) (*Profile, error) {
	if active != nil && a.Recipient != active.Recipient {
		return nil, ErrBackup
	}
	if !a.CheckRecipient(ctx) {
		return nil, ErrBackup
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	sshPub, e := ssh.NewPublicKey(pub)
	if e != nil {
		return nil, e
	}
	block, e := ssh.MarshalPrivateKey(key, "rp-"+m.Node)
	if e != nil {
		return nil, e
	}
	p := &Profile{Account: a, ID: randomID(), PublicKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))}
	p.Folder = "rp-" + m.Node + "-" + p.ID
	if active != nil {
		p.Folder = active.Folder
	}
	if e = os.Mkdir(m.dir(p.ID), 0700); e != nil {
		return nil, e
	}
	conf := fmt.Sprintf(`Host rp-vault
 HostName %s
 Port 23
 User %s
 IdentityFile %s
 IdentitiesOnly yes
 IdentityAgent none
 BatchMode yes
 StrictHostKeyChecking yes
 HostKeyAlgorithms ssh-ed25519
 UserKnownHostsFile %s
 GlobalKnownHostsFile /dev/null
 UpdateHostKeys no
 ConnectTimeout 10
 ServerAliveInterval 15
 ServerAliveCountMax 2
`, a.Host, a.User, m.dir(p.ID, "identity"), m.dir(p.ID, "known_hosts"))
	for name, data := range map[string][]byte{"identity": pem.EncodeToMemory(block), "known_hosts": []byte("[" + a.Host + "]:23 " + HetznerHostKey + "\n"), "ssh.conf": []byte(conf)} {
		if e = replaceFile(m.dir(p.ID, name), data); e != nil {
			return nil, e
		}
	}
	if e = m.save(p); e != nil {
		return nil, e
	}
	return p, replaceFile(m.dir("pending"), []byte(p.ID))
}

func (m Manager) Apply(ctx context.Context, action Action) AccountStatus {
	fail := func(code string) AccountStatus { return AccountStatus{Error: code} }
	if !action.Valid() || !m.valid() {
		return fail("invalid")
	}
	if e := os.MkdirAll(m.dir(), 0700); e != nil {
		return fail("profile")
	}
	info, e := os.Lstat(m.dir())
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return fail("profile")
	}
	lock, e := os.Open(m.dir())
	if e != nil {
		return fail("profile")
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return fail("busy")
	}
	s := m.Status()
	if s.Error != "" {
		return s
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	p := s.Pending
	base := s.Active
	if base == nil {
		base = s.Disconnected
	}
	switch action.Operation {
	case "disconnect":
		if s.Active == nil || s.Active.ID != action.ID || p != nil {
			return fail("stale")
		}
		return m.disconnect(ctx, s.Active)
	case "prepare", "replace":
		if action.Operation == "replace" && (s.Active == nil || s.Active.ID != action.ID || s.Active.User == action.Account.User) {
			return fail("stale")
		}
		if p != nil {
			if p.Account == action.Account {
				return s
			}
			return fail("stale")
		}
		s.Pending, e = m.prepare(ctx, action.Account, base)
		if e != nil {
			return fail("invalid")
		}
		return s
	case "test":
		if p == nil || p.ID != action.ID {
			p = s.Active
		}
		if p == nil || p.ID != action.ID {
			return fail("stale")
		}
		if m.exchange(ctx, p, "", nil) != nil {
			return fail("sftp")
		}
		now := time.Now().UTC()
		p.Tested = &now
		if m.save(p) != nil {
			return fail("profile")
		}
		return s
	}
	if p == nil || p.ID != action.ID {
		return fail("stale")
	}
	if action.Operation == "discard" {
		if os.Remove(m.dir("pending")) != nil {
			return fail("profile")
		}
		if os.Remove(m.dir(p.ID, "identity")) != nil {
			return fail("profile")
		}
		return m.Status()
	}
	if p.Tested == nil || p.Tested.After(time.Now()) || time.Since(*p.Tested) > 30*time.Minute {
		return fail("expired")
	}
	if code := m.activate(ctx, p, base); code != "" {
		return fail(code)
	}
	return m.Status()
}
