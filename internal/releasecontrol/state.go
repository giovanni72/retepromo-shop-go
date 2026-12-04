package releasecontrol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"app/internal/diskatomic"
	"app/internal/releasefeed"
)

const (
	Preflight = "preflight"
	BackedUp  = "backed_up"
	Migrating = "migrating"
	Switching = "switching"
	stateName = "activation.json"
	fenceName = "activation.pending"
)

type Release struct {
	Directory      string `json:"directory"`
	Version        string `json:"version"`
	ManifestSHA256 string `json:"manifest_sha256"`
	BinarySHA256   string `json:"binary_sha256"`
	Channel        string `json:"channel"`
	Sequence       int64  `json:"sequence"`
	FeedSHA256     string `json:"feed_sha256"`
}

type Attempt struct {
	Target Release `json:"target"`
	Phase  string  `json:"phase"`
	Backup string  `json:"backup"`
}

type State struct {
	Format       int      `json:"format"`
	ConfigSHA256 string   `json:"config_sha256"`
	Active       Release  `json:"active"`
	Pending      *Attempt `json:"pending,omitempty"`
}

func Load(root string) (State, error) {
	name := filepath.Join(root, stateName)
	info, err := os.Lstat(name)
	if err != nil {
		return State{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		return State{}, errors.New("registro di attivazione non regolare o scrivibile da terzi")
	}
	file, err := os.Open(name)
	if err != nil {
		return State{}, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8193))
	var state State
	if err != nil || len(data) > 8192 || json.Unmarshal(data, &state) != nil || !state.valid() {
		return State{}, errors.New("registro di attivazione non valido")
	}
	return state, nil
}

func Save(root string, state State) error {
	if !state.valid() {
		return errors.New("registro di attivazione non valido")
	}
	file, err := os.CreateTemp(root, ".activation-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	// App and worker can read the journal through the shared deployment root.
	err = file.Chmod(0o644)
	if err == nil {
		err = json.NewEncoder(file).Encode(state)
	}
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(root, stateName)); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func Fenced(root string) (bool, error) {
	_, err := os.Lstat(filepath.Join(root, fenceName))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func Fence(root string) error {
	file, err := os.OpenFile(filepath.Join(root, fenceName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := errors.Join(file.Sync(), file.Close()); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func Unfence(root string) error {
	if err := os.Remove(filepath.Join(root, fenceName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return diskatomic.SyncDir(root)
}

func (s State) valid() bool {
	if s.Format != 1 || !releasefeed.ValidDigest(s.ConfigSHA256) || !s.Active.valid() {
		return false
	}
	if s.Pending == nil {
		return true
	}
	switch s.Pending.Phase {
	case Preflight, BackedUp, Migrating, Switching:
	default:
		return false
	}
	return s.Pending.Target.valid() && validComponent(s.Pending.Backup)
}

func (r Release) valid() bool {
	return validComponent(r.Directory) && releasefeed.ValidVersion(r.Version) && releasefeed.ValidChannel(r.Channel) && r.Sequence > 0 &&
		releasefeed.ValidDigest(r.ManifestSHA256) && releasefeed.ValidDigest(r.BinarySHA256) && releasefeed.ValidDigest(r.FeedSHA256)
}

func validComponent(name string) bool {
	return name != "" && name != "." && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, "/\\\x00")
}

func ConfigDigest(value func(string) string) string {
	material := make(map[string]string)
	for _, key := range []string{"APP_KEY", "APP_PREVIOUS_KEYS", "APP_CIPHER", "SHOP_APP_KEY", "DATABASE_URL", "DB_WRITE_URL", "DB_READ_HOSTS", "CATALOG_MEDIA_ROOT"} {
		material[key] = value(key)
	}
	data, _ := json.Marshal(material)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func Directory(root string, release Release) string {
	return filepath.Join(root, "releases", release.Directory)
}
