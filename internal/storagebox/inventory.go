package storagebox

import (
	"archive/tar"
	"context"
	"io/fs"
	"os"
)

// Inventory holds metadata only. New files belong to the next snapshot.
// Replaced, missing or modified files invalidate this capture.
type Inventory struct {
	root  *os.Root
	files []entry
}
type entry struct {
	path string
	info fs.FileInfo
}

func Capture(ctx context.Context, dir string) (*Inventory, error) {
	info, e := os.Lstat(dir)
	if e != nil || !info.IsDir() {
		return nil, ErrBackup
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return nil, e
	}
	inv := &Inventory{root: root}
	e = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		item, err := d.Info()
		if err != nil {
			return err
		}
		if !item.IsDir() && !item.Mode().IsRegular() {
			return ErrBackup
		}
		inv.files = append(inv.files, entry{path, item})
		return nil
	})
	if e != nil {
		root.Close()
		return nil, e
	}
	return inv, nil
}
func (i *Inventory) Close() error { return i.root.Close() }
func (i *Inventory) Write(ctx context.Context, t *tar.Writer, prefix string) error {
	for _, file := range i.files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if e := addEntry(i.root, t, prefix, file.path, file.info.IsDir(), file.info); e != nil {
			return e
		}
	}
	return nil
}
