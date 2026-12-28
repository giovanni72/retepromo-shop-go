package shops

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"

	"app/internal/diskatomic"
	"app/internal/storagebox"
)

func (n *Network) remoteMetadata(ctx context.Context, point string) ([]byte, error) {
	storagebox.Progress(ctx, "Verifica archivio")
	var raw []byte
	e := n.destination().Read(ctx, point, storagebox.Bundle, func(r io.Reader) error {
		t := tar.NewReader(r)
		var e error
		raw, e = storagebox.Metadata(t, "shop.json")
		if e != nil {
			return e
		}
		for {
			_, e = t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
		}
		return storagebox.Verify(ctx, storagebox.Database, r)
	})
	return raw, e
}

func (n *Network) loadRemote(ctx context.Context, s Store, m *snapshot) error {
	storagebox.Progress(ctx, "Ripristino file e database")
	return n.destination().Read(ctx, m.point, storagebox.Bundle, func(r io.Reader) error {
		t := tar.NewReader(r)
		raw, e := storagebox.Metadata(t, "shop.json")
		if e != nil || !bytes.Equal(raw, m.metadata) {
			return ErrDamagedArchive
		}
		root, e := os.OpenRoot(filepath.Join(n.root, s.ID))
		if e != nil {
			return e
		}
		defer root.Close()
		var image, stage string
		defer func() {
			if stage != "" {
				os.RemoveAll(stage)
			}
		}()
		finish := func() error {
			if image == "" {
				return nil
			}
			dst := filepath.Join(n.root, image)
			source := dst
			if stage != "" {
				source = stage
			}
			f, e := os.Open(filepath.Join(source, "original"))
			if e != nil {
				return e
			}
			sum := sha256.New()
			_, e = io.Copy(sum, f)
			f.Close()
			if e != nil || hex.EncodeToString(sum.Sum(nil)) != filepath.Base(dst) {
				return ErrDamagedArchive
			}
			if stage != "" {
				if e = diskatomic.RenameNew(stage, dst); e != nil {
					return e
				}
				stage = ""
			}
			return nil
		}
		for {
			h, e := t.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if strings.HasPrefix(h.Name, "media/") {
				if image != "" {
					return ErrDamagedArchive
				}
				if e = storagebox.Extract(root, h, t); e != nil {
					return e
				}
				continue
			}
			parts := strings.SplitN(h.Name, "/", 5)
			if len(parts) != 5 || parts[0] != "shared-catalog" || parts[1] != "v1" || !digestPattern.MatchString(parts[3]) || parts[2] != parts[3][:2] {
				return ErrDamagedArchive
			}
			prefix := strings.Join(parts[:4], "/")
			if prefix != image {
				if parts[4] != "" || h.Typeflag != tar.TypeDir {
					return ErrDamagedArchive
				}
				if e = finish(); e != nil {
					return e
				}
				image = prefix
				dst := filepath.Join(n.root, image)
				if _, e = os.Lstat(dst); os.IsNotExist(e) {
					if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
						return e
					}
					stage, e = os.MkdirTemp(filepath.Dir(dst), ".restore-")
					if e != nil {
						return e
					}
				} else if e != nil {
					return e
				}
				continue
			}
			if stage != "" {
				dir, e := os.OpenRoot(stage)
				if e != nil {
					return e
				}
				h.Name = parts[4]
				e = storagebox.Extract(dir, h, t)
				dir.Close()
				if e != nil {
					return e
				}
			}
		}
		if e = finish(); e != nil {
			return e
		}
		return n.restoreDatabase(ctx, s, r)
	})
}
