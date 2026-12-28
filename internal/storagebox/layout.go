package storagebox

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"syscall"
)

const SplitLayout = "split-v1"

// Only managed, newly provisioned profiles opt in. Existing archives and
// deployment snapshots keep their original URL and identifier.
func (v Repository) For(kind string) Repository {
	if !v.Split || (kind != "database" && kind != "registry") {
		return v
	}
	if !strings.HasSuffix(v.URL, "/data") && !strings.HasSuffix(v.URL, ":data") {
		return Repository{}
	}
	v.URL = strings.TrimSuffix(v.URL, "data") + kind
	v.Split = false
	return v
}

func (v Repository) Repositories() []Repository {
	if !v.Split {
		return []Repository{v}
	}
	return []Repository{v, v.For("database"), v.For("registry")}
}

func (v Repository) lockFile() (*os.File, error) {
	for _, kind := range []string{"database", "registry"} {
		if strings.HasSuffix(v.URL, "/"+kind) || strings.HasSuffix(v.URL, ":"+kind) {
			f, e := os.OpenFile(v.PasswordFile+"."+kind+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
			if e != nil {
				return nil, e
			}
			if info, e := f.Stat(); e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
				f.Close()
				return nil, ErrBackup
			}
			return f, nil
		}
	}
	return os.Open(v.PasswordFile)
}

// Reading the configuration needs no Restic lock. Taking one would fail during
// an exclusive check and could reject the promotion of a finished copy.
func (v Repository) config(ctx context.Context) ([]byte, error) {
	return v.Command(ctx, "cat", "config", "--no-lock").Output()
}

func (v Repository) Probe(ctx context.Context) error {
	_, e := v.config(ctx)
	return e
}

func (v Repository) openRepository(ctx context.Context, expected string) (string, error) {
	if !v.Valid() {
		return "", ErrBackup
	}
	config, e := v.config(ctx)
	if e != nil && expected == "" {
		if e = v.Command(ctx, "init").Run(); e != nil {
			return "", e
		}
		config, e = v.config(ctx)
	}
	var repo struct{ ID string }
	if e != nil || json.Unmarshal(config, &repo) != nil || !ID.MatchString(repo.ID) || expected != "" && expected != repo.ID {
		return "", ErrBackup
	}
	return repo.ID, nil
}
