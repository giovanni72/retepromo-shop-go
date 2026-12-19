package media

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/storage"

	"app/internal/mediaquota"
)

type mediaScope interface{ ManagedMedia() bool }

type rendition struct {
	path  string
	data  []byte
	delta int64
}

func (c Copies) renditions(f File) []rendition {
	var out []rendition
	if c.thumbnail != nil {
		out = append(out, rendition{path: f.Thumbnail(), data: c.thumbnail})
	}
	for profile, data := range c.profiles {
		out = append(out, rendition{path: f.responsivePath(profile), data: data})
	}
	return out
}

// Hold one shop's lock from accounting through the last atomic rename. Never
// change existing renditions until the entire replacement fits.
func (f File) writeMedia(ctx context.Context, original io.Reader, copies Copies, clear bool) error {
	files := copies.renditions(f)
	if laravel.ServicesOf[mediaScope](ctx).ManagedMedia() {
		disk, ok := config.From(ctx).Filesystems.Disks[Disk].(config.LocalDisk)
		if !ok || !filepath.IsAbs(disk.Root) {
			return mediaquota.ErrPolicy
		}
		lock, err := mediaquota.Lock(ctx, disk.Root)
		if err != nil {
			return err
		}
		defer lock.Close()
		limit, err := mediaquota.Limit(lock)
		if err != nil {
			return err
		}
		if limit > 0 {
			if err := f.checkQuota(ctx, disk.Root, limit, files, original != nil, clear); err != nil {
				return err
			}
			if original != nil {
				original = &exactSource{source: original, remaining: f.ByteSize}
			}
		}
	}
	disk := storage.Use(Disk)
	if clear {
		if err := disk.DeleteDirectory(ctx, f.StorageKey+"/responsive-v1"); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := disk.Put(ctx, file.path, file.data); err != nil {
			return err
		}
	}
	if original != nil {
		return disk.WriteStream(ctx, f.Original(), original)
	}
	return nil
}

func (f File) checkQuota(ctx context.Context, root string, limit int64, files []rendition, adding, clear bool) error {
	var delta int64
	if adding {
		if f.ByteSize < 1 || f.ByteSize > MaxDocumentBytes {
			return ErrFileSize
		}
		delta = f.ByteSize
	}
	if clear {
		bytes, e := mediaquota.Usage(ctx, filepath.Join(root, f.StorageKey, "responsive-v1"))
		if e != nil && !os.IsNotExist(e) {
			return mediaquota.ErrPolicy
		}
		delta -= bytes
	}
	for i, file := range files {
		size := int64(len(file.data))
		if !adding && (!clear || file.path == f.Thumbnail()) {
			info, e := os.Lstat(filepath.Join(root, file.path))
			if e == nil && info.Mode().IsRegular() {
				size -= info.Size()
			} else if !os.IsNotExist(e) {
				return mediaquota.ErrPolicy
			}
		}
		files[i].delta = size
		delta += size
	}
	if delta > 0 {
		used, e := mediaquota.Usage(ctx, root)
		if e != nil {
			return mediaquota.ErrPolicy
		}
		if delta > limit-used {
			return mediaquota.ErrFull
		}
	}
	// Write shrinking replacements first, so even an interrupted batch fits.
	slices.SortFunc(files, func(a, b rendition) int { return cmp.Compare(a.delta, b.delta) })
	return nil
}

// Reject a stream that differs from its inspected length, before publication.
type exactSource struct {
	source    io.Reader
	remaining int64
}

func (r *exactSource) Read(p []byte) (int, error) {
	n, err := r.source.Read(p[:min(int64(len(p)), r.remaining+1)])
	r.remaining -= int64(n)
	if r.remaining < 0 || errors.Is(err, io.EOF) && r.remaining != 0 {
		return 0, ErrFileSize
	}
	return n, err
}

func WriteError(ctx context.Context, field string, err error) error {
	if errors.Is(err, mediaquota.ErrFull) {
		return invalidFile(ctx, field, mediaquota.ErrFull.Error(), "Insufficient media space. Permanently delete trashed files or request more space.")
	}
	if errors.Is(err, mediaquota.ErrPolicy) {
		return invalidFile(ctx, field, mediaquota.ErrPolicy.Error(), "Unable to check media quota. Try again or contact the store manager.")
	}
	return err
}
