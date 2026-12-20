package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const SharedPrefix = "/catalog-shared/v1/"

var sharedDigest = regexp.MustCompile("^[a-f0-9]{64}$")

// SharedArchive receives only catalog images explicitly published by the central store.
type SharedArchive struct{ Root string }

func (a SharedArchive) bundle(hash string) string {
	return filepath.Join(a.Root, "v1", hash[:2], hash)
}

func (a SharedArchive) Publish(ctx context.Context, source string, f File) (string, error) {
	if a.Root == "" || source == "" || !filepath.IsLocal(f.StorageKey) || filepath.Base(f.StorageKey) != f.StorageKey || f.StorageKey == "." || !f.IsImage() || f.TrashedAt != nil || f.Purging {
		return "", os.ErrInvalid
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.Open(f.Original())
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, MaxBytes+1))
	if err != nil {
		return "", err
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	url := SharedPrefix + hash + "/original"
	dest := a.bundle(hash)
	if _, err = os.Stat(filepath.Join(dest, "original")); err == nil {
		return url, nil
	}
	info, copies, err := InspectImage(ctx, bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	info.StorageKey = f.StorageKey
	parent := filepath.Dir(dest)
	if err = os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	temp, err := os.MkdirTemp(parent, ".publish-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	// Registered media are immutable. Reuse an inode only for byte-identical representations.
	write := func(name, key string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := filepath.Join(temp, name)
		if stat, e := root.Lstat(key); e == nil && stat.Mode().IsRegular() && stat.Size() == int64(len(data)) {
			if existing, e := root.ReadFile(key); e == nil && bytes.Equal(existing, data) && os.Link(filepath.Join(source, key), target) == nil {
				return nil
			}
		}
		return os.WriteFile(target, data, 0600)
	}
	if err = write("original", f.Original(), raw); err != nil {
		return "", err
	}
	if err = write("thumbnail", f.Thumbnail(), copies.thumbnail); err != nil {
		return "", err
	}
	for profile, data := range copies.profiles {
		if err = write(profile, info.responsivePath(profile), data); err != nil {
			return "", err
		}
	}
	if err = os.Rename(temp, dest); err != nil {
		if _, check := os.Stat(filepath.Join(dest, "original")); check != nil {
			return "", err
		}
	}
	return url, nil
}

func SharedHash(url string) string {
	tail, ok := strings.CutPrefix(url, SharedPrefix)
	hash, profile, found := strings.Cut(tail, "/")
	if !ok || !found || !sharedDigest.MatchString(hash) || !ValidProfile(profile) {
		return ""
	}
	return hash
}

// Serve is called after host resolution and authorization of this digest.
func (a SharedArchive) Serve(w http.ResponseWriter, r *http.Request, allowed func(string) bool) {
	hash := SharedHash(r.URL.Path)
	if a.Root == "" || hash == "" || (r.Method != "GET" && r.Method != "HEAD") || allowed == nil || !allowed(hash) {
		http.NotFound(w, r)
		return
	}
	profile := filepath.Base(r.URL.Path)
	root, err := os.OpenRoot(a.Root)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	dir := filepath.Join("v1", hash[:2], hash)
	f, err := root.Open(filepath.Join(dir, profile))
	if os.IsNotExist(err) && profile != "thumbnail" {
		f, err = root.Open(filepath.Join(dir, "original"))
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", fmt.Sprintf(`"v1-%s-%s"`, hash, profile))
	http.ServeContent(w, r, profile, stat.ModTime(), f)
}

func (a SharedArchive) HasOriginal(hash string) bool {
	if !sharedDigest.MatchString(hash) {
		return false
	}
	raw, e := os.ReadFile(filepath.Join(a.bundle(hash), "original"))
	return e == nil && fmt.Sprintf("%x", sha256.Sum256(raw)) == hash
}
func (a SharedArchive) Receive(ctx context.Context, hash string, raw []byte) error {
	if a.Root == "" || len(raw) > MaxBytes || fmt.Sprintf("%x", sha256.Sum256(raw)) != hash {
		return os.ErrInvalid
	}
	if e := os.MkdirAll(a.Root, 0700); e != nil {
		return e
	}
	dir, e := os.MkdirTemp(a.Root, ".receive-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	info, _, e := InspectImage(ctx, bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return e
	}
	info.StorageKey = filepath.Base(dir)
	if e = os.WriteFile(filepath.Join(dir, "original"), raw, 0600); e != nil {
		return e
	}
	if _, e = a.Publish(ctx, a.Root, info); e != nil {
		return e
	}
	if !a.HasOriginal(hash) {
		return os.ErrInvalid
	}
	return nil
}
