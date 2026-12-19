package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/mediaquota"
)

const pruneAge = 24 * time.Hour
const storageTemporaryPrefix = ".laravel-storage-"

type PruneReport struct {
	Files int
	Bytes int64
	Busy  int
}

type pruneCandidate struct {
	name      string
	info      fs.FileInfo
	temporary bool
}

func Prune(ctx context.Context, dryRun bool) (PruneReport, error) {
	var report PruneReport
	root, err := openMediaRoot(ctx)
	if errors.Is(err, fs.ErrNotExist) {
		return report, nil
	}
	if err != nil {
		return report, err
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		return report, err
	}
	defer directory.Close()
	cutoff := date.Now(ctx).Add(-pruneAge)
	for {
		if ctx.Err() != nil {
			return report, ctx.Err()
		}
		entries, err := directory.ReadDir(100)
		if err != nil && !errors.Is(err, io.EOF) {
			return report, err
		}
		var keys []string
		for _, entry := range entries {
			if entry.IsDir() && storageToken(entry.Name()) {
				keys = append(keys, entry.Name())
			}
		}
		if err := pruneBatch(ctx, root, keys, cutoff, dryRun, &report); err != nil {
			return report, err
		}
		if errors.Is(err, io.EOF) {
			return report, nil
		}
	}
}

func pruneBatch(ctx context.Context, root *os.Root, keys []string, cutoff time.Time, dryRun bool, report *PruneReport) error {
	if len(keys) == 0 {
		return nil
	}
	known, err := allFiles.WhereIn("storage_key", keys).Pluck[string](db.Writer(ctx), "storage_key")
	if err != nil {
		return err
	}
	registered := make(map[string]bool, len(known))
	for _, key := range known {
		registered[key] = true
	}
	for _, key := range keys {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := pruneStorageKey(ctx, root, key, registered[key], cutoff, dryRun, report); err != nil {
			return fmt.Errorf("pulizia del media %q: %w", key, err)
		}
	}
	return nil
}

func pruneStorageKey(ctx context.Context, root *os.Root, key string, registered bool, cutoff time.Time, dryRun bool, report *PruneReport) error {
	object, err := openPruneDirectory(root, key)
	if err != nil || object == nil {
		return err
	}
	defer object.Close()
	responsive, err := openPruneDirectory(object, "responsive-v1")
	if err != nil {
		return err
	}
	if responsive != nil {
		defer responsive.Close()
	}
	originals, err := pruneCandidates(object, false, registered, cutoff)
	if err != nil {
		return err
	}
	copies, err := pruneCandidates(responsive, true, registered, cutoff)
	if err != nil || len(originals)+len(copies) == 0 {
		return err
	}
	return db.Transaction(db.Writer(ctx), func(ctx context.Context) error {
		locked, err := tryStorageKey(ctx, key)
		if err != nil {
			return err
		}
		if !locked {
			report.Busy++
			return nil
		}
		file, err := allFiles.WhereEq("storage_key", key).Select("id", "purging").First[File](ctx)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if file.Purging {
			return nil
		}
		registered := file.ID != 0
		if !dryRun {
			rootPath, lock, err := lockMedia(ctx)
			if err != nil {
				return err
			}
			if lock != nil {
				defer lock.Close()
				if err := mediaquota.Invalidate(rootPath); err != nil {
					return err
				}
			}
		}
		before := report.Files
		if err := pruneFiles(object, originals, registered, cutoff, dryRun, report); err != nil {
			return err
		}
		if err := pruneFiles(responsive, copies, registered, cutoff, dryRun, report); err != nil {
			return err
		}
		if !dryRun && !registered && report.Files != before {
			if err := removeEmptyPruneDirectory(object, "responsive-v1", responsive); err != nil {
				return err
			}
			return removeEmptyPruneDirectory(root, key, object)
		}
		return nil
	})
}

func pruneCandidates(directory *os.Root, responsive, registered bool, cutoff time.Time) ([]pruneCandidate, error) {
	if directory == nil {
		return nil, nil
	}
	entries, err := fs.ReadDir(directory.FS(), ".")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []pruneCandidate
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		suffix, temporary := strings.CutPrefix(name, storageTemporaryPrefix)
		if temporary {
			if !storageToken(suffix) {
				continue
			}
		} else if registered || !technicalFile(name, responsive) {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() && !info.ModTime().After(cutoff) {
			result = append(result, pruneCandidate{name: name, info: info, temporary: temporary})
		}
	}
	return result, nil
}

func pruneFiles(directory *os.Root, files []pruneCandidate, registered bool, cutoff time.Time, dryRun bool, report *PruneReport) error {
	for _, candidate := range files {
		if registered && !candidate.temporary {
			continue
		}
		info, err := directory.Lstat(candidate.name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !os.SameFile(info, candidate.info) ||
			info.Size() != candidate.info.Size() || !info.ModTime().Equal(candidate.info.ModTime()) || info.ModTime().After(cutoff) {
			continue
		}
		if !dryRun {
			if err := directory.Remove(candidate.name); err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return err
			}
		}
		report.Files++
		report.Bytes += info.Size()
	}
	return nil
}

func technicalFile(name string, responsive bool) bool {
	if !responsive {
		return name == "original" || name == "thumbnail.png"
	}
	profile, extension, ok := strings.Cut(name, ".")
	return ok && profile != "original" && profile != "thumbnail" && ValidProfile(profile) &&
		(extension == "png" || extension == "jpeg")
}

func storageToken(value string) bool {
	if len(value) < 26 || len(value) > 80 {
		return false
	}
	for i := range len(value) {
		ch := value[i]
		if !(ch >= 'A' && ch <= 'Z') && !(ch >= '2' && ch <= '7') {
			return false
		}
	}
	return true
}

func openPruneDirectory(parent *os.Root, name string) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.IsDir() {
		return nil, err
	}
	directory, err := parent.OpenRoot(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	opened, err := directory.Stat(".")
	if err != nil || !os.SameFile(opened, info) {
		directory.Close()
		return nil, err
	}
	return directory, nil
}

func removeEmptyPruneDirectory(parent *os.Root, name string, directory *os.Root) error {
	if directory == nil {
		return nil
	}
	info, err := parent.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return err
	}
	opened, err := directory.Stat(".")
	if err != nil || !os.SameFile(opened, info) {
		return err
	}
	err = parent.Remove(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, syscall.EEXIST) {
		return nil
	}
	return err
}
