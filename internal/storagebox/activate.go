package storagebox

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Both the probe and the encrypted recovery receipt must survive an SFTP round trip.
func (m Manager) exchange(ctx context.Context, p *Profile, name string, data []byte) error {
	dir, err := os.MkdirTemp(Scratch, "account-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	probe := name == ""
	if probe {
		name = ".probe-" + randomID()
		data = []byte(randomID())
	}
	put, get := filepath.Join(dir, "put"), filepath.Join(dir, "get")
	if err = os.WriteFile(put, data, 0600); err != nil {
		return err
	}
	path := p.Folder + "/" + name
	batch := fmt.Sprintf("-mkdir %s\nput %s %s\nget %s %s\n", p.Folder, put, path, path, get)
	if probe {
		batch += "rm " + path + "\n"
	}
	cmd := exec.CommandContext(ctx, "sftp", "-q", "-F", m.repo(p).SSHConfig, "-b", "-", "rp-vault")
	cmd.Stdin = strings.NewReader(batch)
	if err = cmd.Run(); err != nil {
		return err
	}
	read, err := os.ReadFile(get)
	if err != nil || !bytes.Equal(data, read) {
		return ErrBackup
	}
	return nil
}

func (m Manager) ensurePassword(first bool) error {
	path := m.dir("password")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) && first {
		var b [48]byte
		rand.Read(b[:])
		return replaceFile(path, []byte(hex.EncodeToString(b[:])+"\n"))
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() < 32 || info.Mode().Perm() != 0600 {
		return ErrBackup
	}
	return nil
}

func (m Manager) seal(ctx context.Context, p *Profile) error {
	var body bytes.Buffer
	archive := tar.NewWriter(&body)
	for _, name := range []string{"store.env", "shops.env", "vault/password"} {
		path := filepath.Join(m.Home, name)
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return ErrBackup
		}
		data, e := os.ReadFile(path)
		if e != nil || len(data) == 0 || AddBytes(archive, name, data) != nil {
			return ErrBackup
		}
	}
	if p.DatabaseID != "" {
		layout, err := json.Marshal(map[string]string{"data": p.RepositoryID, "database": p.DatabaseID, "registry": p.RegistryID})
		if err != nil || AddBytes(archive, "vault/repositories.json", layout) != nil {
			return ErrBackup
		}
	}
	if archive.Close() != nil {
		return ErrBackup
	}
	cmd := exec.CommandContext(ctx, "age", "-a", "-r", p.Recipient)
	cmd.Stdin = &body
	sealed, e := cmd.Output()
	if e != nil || !bytes.HasPrefix(sealed, []byte("-----BEGIN AGE ENCRYPTED FILE-----")) {
		return ErrBackup
	}
	name := fmt.Sprintf("recovery-%x.age", sha256.Sum256(sealed))
	if e = m.exchange(ctx, p, name, sealed); e != nil {
		return e
	}
	p.Receipt = name
	return replaceFile(m.dir(p.ID, "recovery.age"), sealed)
}

func (m Manager) activate(ctx context.Context, p, active *Profile) string {
	v := m.repo(p)
	if m.ensurePassword(active == nil) != nil || !v.Valid() {
		return "profile"
	}
	// Never reinitialise a replacement or switch away from existing restore points.
	if active != nil {
		p.RepositoryID, p.DatabaseID, p.RegistryID = active.RepositoryID, active.DatabaseID, active.RegistryID
	}
	var e error
	if p.RepositoryID, e = v.openRepository(ctx, p.RepositoryID); e != nil {
		return "repository"
	}
	if active == nil || active.DatabaseID != "" {
		v.Split = true
		if p.DatabaseID, e = v.For("database").openRepository(ctx, p.DatabaseID); e != nil {
			return "repository"
		}
		if p.RegistryID, e = v.For("registry").openRepository(ctx, p.RegistryID); e != nil || p.DatabaseID == p.RegistryID || p.RepositoryID == p.DatabaseID || p.RepositoryID == p.RegistryID {
			return "repository"
		}
	}
	if m.seal(ctx, p) != nil {
		return "receipt"
	}
	snapshot, _, e := v.Save(ctx, "@central", "setup", Media, func(w io.Writer) error {
		t := tar.NewWriter(w)
		for _, name := range []string{"store.env", "shops.env"} {
			data, err := os.ReadFile(filepath.Join(m.Home, name))
			if err != nil || AddBytes(t, name, data) != nil {
				return ErrBackup
			}
		}
		return t.Close()
	})
	if e != nil {
		return "verify"
	}
	now := time.Now().UTC()
	p.Snapshot = snapshot
	p.Activated = &now
	if m.save(p) != nil {
		return "profile"
	}
	settings := fmt.Sprintf(`SHOPS_BOX_PROFILE=%s
SHOPS_RESTIC_REPOSITORY=%s
SHOPS_RESTIC_SSH_CONFIG=%s
SHOPS_RESTIC_PASSWORD_FILE=%s
SHOPS_RESTIC_TMPDIR=%s
SHOPS_BACKUP_NODE=%s
SHOPS_BACKUP_HOME=%s
SHOPS_BACKUP_INITIAL_FULL=true
`, p.ID, v.URL, v.SSHConfig, v.PasswordFile, v.Scratch, v.Node, m.Home)
	if v.Split {
		settings += "SHOPS_BOX_LAYOUT=" + SplitLayout + "\n"
	}
	if replaceFile(m.dir("settings"), []byte(settings)) != nil {
		return "profile"
	}
	if replaceFile(m.dir("managed"), []byte(p.ID)) != nil {
		return "profile"
	}
	_ = os.Remove(m.dir("pending"))
	return ""
}
