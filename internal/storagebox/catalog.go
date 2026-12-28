package storagebox

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

const CatalogFile = "rp-catalog.json"

type CatalogLink struct {
	Snapshot string
	Digests  []string
}

// Keep the original stream for the post-upload hash. During restore, substitute
// only the authorized directories, before passing the dump through unchanged.
func (v *Access) Read(ctx context.Context, id, name string, consume func(io.Reader) error) error {
	if name != Media && name != Bundle {
		return v.readRaw(ctx, id, name, consume)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		e := v.readRaw(ctx, id, name, func(src io.Reader) error {
			in := tar.NewReader(src)
			out := tar.NewWriter(w)
			linked := false
			for {
				h, e := in.Next()
				if e == io.EOF {
					break
				}
				if e != nil {
					return e
				}
				if h.Name == CatalogFile {
					if linked || h.Typeflag != tar.TypeReg || h.Size < 1 || h.Size > 64<<20 {
						return ErrBackup
					}
					data, e := io.ReadAll(in)
					var link CatalogLink
					if e != nil || json.Unmarshal(data, &link) != nil || link.Snapshot == id {
						return ErrBackup
					}
					if e = v.readCatalog(ctx, link, out); e != nil {
						return e
					}
					linked = true
					continue
				}
				if linked {
					return ErrBackup
				}
				if e = out.WriteHeader(h); e != nil {
					return e
				}
				if _, e = io.Copy(out, in); e != nil {
					return e
				}
			}
			if err := out.Close(); err != nil {
				return err
			}
			_, err := io.Copy(w, src)
			return err
		})
		w.CloseWithError(e)
		done <- e
	}()
	e := consume(r)
	r.CloseWithError(e)
	if e != nil {
		cancel()
	}
	return errors.Join(e, <-done)
}

func (v *Access) readCatalog(ctx context.Context, link CatalogLink, out *tar.Writer) error {
	if !ID.MatchString(link.Snapshot) || len(link.Digests) == 0 {
		return ErrBackup
	}
	allowed := map[string]bool{}
	for _, d := range link.Digests {
		if !ID.MatchString(d) {
			return ErrBackup
		}
		if _, ok := allowed[d]; ok {
			return ErrBackup
		}
		allowed[d] = false
	}
	return v.readRaw(ctx, link.Snapshot, Media, func(r io.Reader) error {
		in := tar.NewReader(r)
		for {
			h, e := in.Next()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			parts := strings.SplitN(h.Name, "/", 5)
			if len(parts) != 5 || parts[0] != "shared-catalog" || parts[1] != "v1" || !ID.MatchString(parts[3]) || parts[2] != parts[3][:2] {
				return ErrBackup
			}
			digest := parts[3]
			if _, ok := allowed[digest]; !ok {
				continue
			}
			if e = out.WriteHeader(h); e != nil {
				return e
			}
			if parts[4] == "original" {
				if allowed[digest] || h.Typeflag != tar.TypeReg {
					return ErrBackup
				}
				sum := sha256.New()
				if _, e = io.Copy(io.MultiWriter(sum, out), in); e != nil || hex.EncodeToString(sum.Sum(nil)) != digest {
					return ErrBackup
				}
				allowed[digest] = true
			} else if _, e = io.Copy(out, in); e != nil {
				return e
			}
		}
		for _, ok := range allowed {
			if !ok {
				return ErrBackup
			}
		}
		_, e := io.Copy(io.Discard, r)
		return e
	})
}
