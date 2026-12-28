package storagebox

import (
	"archive/tar"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

func Metadata(t *tar.Reader, name string) ([]byte, error) {
	h, e := t.Next()
	if e != nil || h.Typeflag != tar.TypeReg || h.Name != name || h.Size < 1 || h.Size > 16<<20 {
		return nil, ErrBackup
	}
	return io.ReadAll(t)
}

// Only populate a newly-created tree. Do not follow links or replay permissions.
func Extract(root *os.Root, h *tar.Header, r io.Reader) error {
	name := strings.TrimSuffix(h.Name, "/")
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "\\") {
		return ErrBackup
	}
	if h.Typeflag == tar.TypeDir {
		return root.MkdirAll(name, 0700)
	}
	if h.Typeflag != tar.TypeReg {
		return ErrBackup
	}
	if e := root.MkdirAll(path.Dir(name), 0700); e != nil {
		return e
	}
	mode := fs.FileMode(0600)
	if (strings.HasPrefix(name, "modules/") || strings.HasPrefix(name, "control/releases/")) && h.Mode == 0700 {
		mode = 0700
	}
	f, e := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if e != nil {
		return e
	}
	_, e = io.CopyN(f, r, h.Size)
	return errors.Join(e, f.Sync(), f.Close())
}
