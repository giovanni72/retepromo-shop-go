package shops

import (
	"app/internal/storagebox"
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func writeCatalogFiles(ctx context.Context, t *tar.Writer, root string, paths []string) error {

	for _, path := range paths {
		if e := storagebox.AddTree(ctx, t, filepath.Join(root, path), filepath.ToSlash(path)); e != nil {
			return e
		}
	}
	return nil
}

type catalogVersion struct {
	repository string
	id         string
	paths      map[string]bool
}

func (c *catalogVersion) write(ctx context.Context, t *tar.Writer, root string, paths []string) error {
	if c == nil {
		return writeCatalogFiles(ctx, t, root, paths)
	}
	if len(paths) == 0 {
		return nil
	}
	link := storagebox.CatalogLink{Snapshot: c.id}
	for _, path := range paths {
		if !c.paths[path] {
			return ErrBackup
		}
		link.Digests = append(link.Digests, filepath.Base(path))
	}
	data, e := json.Marshal(link)
	if e != nil || len(data) > 64<<20 {
		return ErrBackup
	}
	return storagebox.AddBytes(t, storagebox.CatalogFile, data)
}

// Content-addressed directories are immutable. Scan once per automatic cycle,
// and reuse a verified snapshot across cycles until the set changes.
func (n *Network) ensureCatalog(ctx context.Context, v *storagebox.Access) (*catalogVersion, error) {
	if cached := n.catalog.Load(); cached != nil && cached.repository == v.URL {
		return cached, nil
	}
	c := &catalogVersion{repository: v.URL, paths: map[string]bool{}}
	root := filepath.Join(n.root, "shared-catalog", "v1")
	for _, base := range []string{filepath.Dir(root), root} {
		if info, err := os.Lstat(base); os.IsNotExist(err) {
			return c, nil
		} else if err != nil || !info.IsDir() {
			return nil, ErrBackup
		}
	}
	dirs, e := os.ReadDir(root)
	if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	var paths []string
	sum := sha256.New()
	for _, d := range dirs {
		if !d.IsDir() || len(d.Name()) != 2 {
			continue
		}
		entries, e := os.ReadDir(filepath.Join(root, d.Name()))
		if e != nil {
			return nil, e
		}
		for _, entry := range entries {
			if !entry.IsDir() || !digestPattern.MatchString(entry.Name()) || entry.Name()[:2] != d.Name() {
				continue
			}
			path := filepath.Join("shared-catalog", "v1", d.Name(), entry.Name())
			if info, e := os.Lstat(filepath.Join(n.root, path, "original")); e != nil || !info.Mode().IsRegular() {
				return nil, ErrBackup
			}
			paths = append(paths, path)
			c.paths[path] = true
			io.WriteString(sum, entry.Name())
		}
	}
	if len(paths) == 0 {
		n.catalog.Store(c)
		return c, nil
	}
	key := "index-" + hex.EncodeToString(sum.Sum(nil))
	raw, e := v.Command(ctx, "snapshots", "--json", "--host", v.Node, "--tag", "rp-v1,verified,@shared-catalog,"+key).Output()
	var points []struct {
		ID, Hostname string
		Tags         []string
	}
	if e != nil || json.Unmarshal(raw, &points) != nil {
		return nil, ErrBackup
	}
	for _, p := range points {
		if storagebox.ID.MatchString(p.ID) && p.Hostname == v.Node && slices.Contains(p.Tags, key) && slices.Contains(p.Tags, "protected") && !slices.Contains(p.Tags, "pending") {
			c.id = p.ID
			break
		}
	}
	if c.id == "" {
		c.id, _, e = v.SaveLinked(ctx, "@shared-catalog", key, storagebox.Media, "", func(w io.Writer) error {
			t := tar.NewWriter(w)
			if e := writeCatalogFiles(ctx, t, n.root, paths); e != nil {
				return e
			}
			return t.Close()
		})
		if e != nil {
			return nil, e
		}
	}
	n.catalog.Store(c)
	return c, nil
}

// Reapply retention across versions of a shop, then remove only catalog
// snapshots with no remaining links. Caller holds the repository lock.
func rotateCatalog(ctx context.Context, v vault, retention []string) error {
	type snapshotTags struct {
		ID, Hostname string
		Tags         []string
	}
	list := func() ([]snapshotTags, error) {
		raw, e := v.Command(ctx, "snapshots", "--json", "--host", v.Node).Output()
		var rows []snapshotTags
		if e != nil || json.Unmarshal(raw, &rows) != nil {
			return nil, ErrBackup
		}
		return rows, nil
	}
	rows, e := list()
	if e != nil {
		return e
	}
	groups := map[string]bool{}
	for _, p := range rows {
		var scope, kind string
		linked := false
		for _, tag := range p.Tags {
			if identifier.MatchString(tag) {
				scope = tag
			}
			if tag == "media" || tag == "full" {
				kind = tag
			}
			if strings.HasPrefix(tag, "uses-") {
				linked = true
			}
		}
		if linked && scope != "" && kind != "" {
			groups[scope+","+kind] = true
		}
	}
	for pair := range groups {
		args := []string{"forget", "--host", v.Node, "--tag", "rp-v1,verified," + pair, "--group-by", "host"}
		if err := v.Command(ctx, append(args, retention...)...).Run(); err != nil {
			return err
		}
	}
	if len(groups) > 0 {
		rows, e = list()
		if e != nil {
			return e
		}
	}
	used := map[string]bool{}
	for _, p := range rows {
		for _, tag := range p.Tags {
			if id, ok := strings.CutPrefix(tag, "uses-"); ok {
				used[id] = true
			}
		}
	}
	for _, p := range rows {
		if p.Hostname == v.Node && storagebox.ID.MatchString(p.ID) && slices.Contains(p.Tags, "@shared-catalog") && slices.Contains(p.Tags, "verified") && slices.Contains(p.Tags, "rp-v1") && !used[p.ID] {
			if e = v.Command(ctx, "forget", p.ID).Run(); e != nil {
				return e
			}
		}
	}
	return nil
}
