package shops

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"

	"app/internal/releasecontrol"
	"app/internal/shopmodules"
	"app/internal/storagebox"
)

// Capture a rebuild kit, excluding runtime sockets, local archives and repository secrets.
func (n *Network) nodeFiles(ctx context.Context, w io.Writer) error {
	home := n.backupHome
	control := filepath.Join(home, "control")
	if !filepath.IsAbs(home) || n.moduleRoot != filepath.Join(home, "modules") || n.root != filepath.Join(home, "shops") {
		return ErrBackup
	}
	state, e := releasecontrol.Load(control)
	if e != nil || state.Pending != nil {
		return ErrBackup
	}
	t := tar.NewWriter(w)
	paths := []string{"store.env", "shops.env", "control/activation.json", "modules/registry.json", "shops/backup-policy.json"}
	seen := map[string][]byte{}
	for _, rel := range paths {
		path := filepath.Join(home, rel)
		info, e := os.Lstat(path)
		if os.IsNotExist(e) && rel == "shops/backup-policy.json" {
			continue
		}
		if e != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return ErrBackup
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		seen[path] = raw
		if e = storagebox.AddBytes(t, rel, raw); e != nil {
			return e
		}
	}
	add := func(path string) error {
		rel, e := filepath.Rel(home, path)
		if e != nil || !filepath.IsLocal(rel) {
			return ErrBackup
		}
		return storagebox.AddTree(ctx, t, path, filepath.ToSlash(rel))
	}
	if e = add(releasecontrol.Directory(control, state.Active)); e != nil {
		return e
	}
	modules, e := shopmodules.Load(n.moduleRoot)
	if e != nil {
		return e
	}
	for _, m := range modules {
		if _, e = shopmodules.VerifyEntry(n.moduleRoot, m); e != nil {
			return e
		}
		if e = add(shopmodules.Directory(n.moduleRoot, m)); e != nil {
			return e
		}
	}
	for path, raw := range seen {
		after, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(raw, after) {
			return ErrBackup
		}
	}
	current, e := releasecontrol.Load(control)
	if e != nil || current.Pending != nil || current.Active != state.Active {
		return ErrBackup
	}
	return t.Close()
}
