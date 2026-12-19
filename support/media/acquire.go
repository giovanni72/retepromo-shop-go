package media

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"golang.org/x/sys/unix"
)

type Acquisition struct {
	Acquired int
	Existing int
	Rejected int
}

var acquiredSources = db.Table("media_acquired_sources")

func Acquire(ctx context.Context, directory string, dryRun bool) (Acquisition, error) {
	var report Acquisition
	if !fs.ValidPath(directory) || strings.ContainsRune(directory, '\\') {
		return report, errors.New("scegli una cartella relativa a library")
	}
	library, err := openAcquisitionLibrary(ctx)
	if err != nil {
		return report, err
	}
	defer library.Close()
	directory, err = resolveAcquisitionDirectory(library, directory)
	if err != nil {
		return report, err
	}
	if !dryRun {
		// Operators may have populated library outside the application.
		if err := invalidateUsage(ctx); err != nil {
			return report, err
		}
	}
	err = fs.WalkDir(library.FS(), directory, func(relative string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if relative == directory {
				return walkErr
			}
			report.Rejected++
			return nil
		}
		if relative == directory {
			return nil
		}
		if excludedSource(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			if !validFolderSource(entry.Name()) {
				report.Rejected++
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !utf8.ValidString(entry.Name()) || CheckFileName(ctx, entry.Name()) != nil {
			report.Rejected++
			return nil
		}
		return acquireFile(ctx, library, relative, dryRun, &report)
	})
	return report, err
}

func openAcquisitionLibrary(ctx context.Context) (*os.Root, error) {
	root, err := openMediaRoot(ctx)
	if err != nil {
		return nil, fmt.Errorf("apertura dell’archivio media: %w", err)
	}
	defer root.Close()
	info, err := root.Lstat("library")
	if err != nil || !info.IsDir() {
		return nil, errors.New("crea una cartella library nello storage media")
	}
	library, err := root.OpenRoot("library")
	if err != nil {
		return nil, err
	}
	actual, err := library.Stat(".")
	if err != nil || !os.SameFile(info, actual) {
		library.Close()
		return nil, errors.New("la cartella library è cambiata durante l’apertura")
	}
	return library, nil
}

func resolveAcquisitionDirectory(library *os.Root, directory string) (string, error) {
	if directory == "." {
		return directory, nil
	}
	checked := "."
	for part := range strings.SplitSeq(directory, "/") {
		if excludedSource(part) || !validFolderSource(part) {
			return "", errors.New("scegli una cartella valida in library")
		}
		info, err := library.Lstat(path.Join(checked, part))
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("cartella non disponibile in library: %q", path.Join(checked, part))
		}
		entries, err := fs.ReadDir(library.FS(), checked)
		if err != nil {
			return "", err
		}
		var actual string
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			onDisk, err := entry.Info()
			if err == nil && os.SameFile(info, onDisk) {
				actual = entry.Name()
				break
			}
		}
		if actual == "" || excludedSource(actual) || !validFolderSource(actual) {
			return "", fmt.Errorf("cartella non disponibile in library: %q", path.Join(checked, part))
		}
		// Use the on-disk name so a case or Unicode alias cannot create another receipt.
		checked = path.Join(checked, actual)
	}
	return checked, nil
}

func excludedSource(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".part") ||
		strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".pending")
}

func validFolderSource(name string) bool {
	return strings.TrimSpace(name) != "" && utf8.ValidString(name) && utf8.RuneCountInString(name) <= 120 &&
		!strings.ContainsRune(name, '\\') && !strings.ContainsFunc(name, unicode.IsControl)
}

func acquireFile(ctx context.Context, library *os.Root, relative string, dryRun bool, report *Acquisition) error {
	raw, err := readAcquisitionSource(library, relative)
	if err != nil {
		report.Rejected++
		return nil
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(raw))
	receipt := fmt.Sprintf("%x", sha256.Sum256([]byte(relative+"\x00"+hash)))
	existing, err := acquiredSources.WhereEq("receipt_key", receipt).Exists(db.Writer(ctx))
	if err != nil {
		return err
	}
	if existing {
		report.Existing++
		return nil
	}
	name := path.Base(relative)
	file, copies, err := InspectFile(ctx, name, bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		report.Rejected++
		return nil
	}
	if dryRun {
		report.Acquired++
		return nil
	}
	registered, err := registerAcquisition(ctx, receipt, relative, hash, file, copies, raw)
	if err != nil {
		return fmt.Errorf("acquisizione di %q: %w", relative, err)
	}
	if registered {
		report.Acquired++
	} else {
		report.Existing++
	}
	return nil
}

func readAcquisitionSource(library *os.Root, relative string) ([]byte, error) {
	file, err := library.OpenFile(relative, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > MaxDocumentBytes {
		return nil, ErrFileSize
	}
	raw, err := io.ReadAll(io.LimitReader(file, MaxDocumentBytes+1))
	if err != nil {
		return nil, err
	}
	after, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != before.Size() || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, errors.New("il file è cambiato durante la lettura")
	}
	return raw, nil
}

func registerAcquisition(ctx context.Context, receipt, relative, hash string, file File, copies Copies, raw []byte) (bool, error) {
	registered, err := db.TransactionValue(ctx, func(ctx context.Context) (bool, error) {
		inserted, err := acquiredSources.InsertOrIgnore(ctx, db.Values{"receipt_key": receipt, "source_path": relative, "sha256": hash})
		if err != nil || inserted == 0 {
			return false, err
		}
		folderID, err := acquisitionFolder(ctx, path.Dir(relative))
		if err != nil {
			return false, err
		}
		name, err := availableCopyName(ctx, folderID, path.Base(relative))
		if err != nil {
			return false, err
		}
		file.FolderID, file.Name, file.StorageKey, file.CreatedAt = folderID, name, rand.Text(), date.Now(ctx)
		if err := file.Register(ctx, bytes.NewReader(raw), copies); err != nil {
			return false, err
		}
		_, err = acquiredSources.WhereEq("receipt_key", receipt).Update(ctx, db.Values{"media_id": file.ID})
		return true, err
	})
	if err != nil {
		return false, errors.Join(err, file.RemoveUnregistered(ctx))
	}
	return registered, nil
}

func acquisitionFolder(ctx context.Context, directory string) (int64, error) {
	parent := int64(RootFolder)
	if _, err := Folders.LockForUpdate().Find[Folder](ctx, parent); err != nil {
		return 0, err
	}
	if directory == "." {
		return parent, nil
	}
	for name := range strings.SplitSeq(directory, "/") {
		query := Folders.WhereEq("parent_id", parent).WhereRaw("lower(name) = lower(?)", name).LockForUpdate()
		folder, err := query.First[Folder](ctx)
		if errors.Is(err, sql.ErrNoRows) {
			if _, err := Folders.InsertOrIgnore(ctx, db.Values{"parent_id": parent, "name": name}); err != nil {
				return 0, err
			}
			folder, err = query.First[Folder](ctx)
		}
		if err != nil {
			return 0, err
		}
		parent = folder.ID
	}
	return parent, nil
}
