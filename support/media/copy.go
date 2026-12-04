package media

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/support/adminlocale"
)

const maxFileName = 180

func CheckFileName(ctx context.Context, name string) error {
	if name == "" || strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		return invalidFile(ctx, "name", "Inserisci un nome valido.", "Enter a valid filename.")
	}
	if utf8.RuneCountInString(name) > maxFileName || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 127 }) {
		return invalidFile(ctx, "name", "Usa fino a 180 caratteri senza caratteri di controllo.", "Use up to 180 characters without control characters.")
	}
	return nil
}

func CopyFile(ctx context.Context, id, folderID int64, name string, authorize func(context.Context) error) (File, error) {
	if err := CheckFileName(ctx, name); err != nil {
		return File{}, err
	}
	var result File
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if err := authorize(ctx); err != nil {
			return err
		}
		source, err := LibraryFiles(ctx).SharedLock().Find[File](ctx, id)
		if err != nil {
			return err
		}
		if source.TrashedAt != nil {
			return invalidFile(ctx, "file", "Ripristina il file prima di copiarlo.", "Restore the file before copying it.")
		}
		if !strings.EqualFold(path.Ext(source.Name), path.Ext(name)) {
			return invalidFile(ctx, "name", "Mantieni l’estensione del file originale.", "Keep the original file extension.")
		}
		if _, err := LibraryFolders(ctx).LockForUpdate().Find[Folder](ctx, folderID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return invalidFile(ctx, "folder_id", "Seleziona una cartella esistente.", "Choose an existing folder.")
			}
			return err
		}
		name, err = availableCopyName(ctx, folderID, name)
		if err != nil {
			return err
		}
		original, err := storage.Use(Disk).ReadStream(ctx, source.Original())
		if errors.Is(err, fs.ErrNotExist) {
			return invalidFile(ctx, "file", "Il file originale non è disponibile.", "The original file is unavailable.")
		}
		if err != nil {
			return err
		}
		defer original.Close()
		stat, err := original.Stat()
		if err != nil {
			return err
		}
		var file File
		var copies Copies
		if source.IsImage() {
			file, copies, err = InspectImage(ctx, original, stat.Size())
		} else {
			file, copies, err = InspectFile(ctx, source.Name, original, stat.Size())
		}
		if err != nil || file.ContentType != source.ContentType {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return invalidFile(ctx, "file", "Impossibile leggere il file originale.", "The original file could not be read.")
		}
		if _, err := original.Seek(0, io.SeekStart); err != nil {
			return err
		}
		file.FolderID, file.Name, file.StorageKey, file.CreatedAt = folderID, name, rand.Text(), date.Now(ctx)
		result = file
		return result.Register(ctx, original, copies)
	})
	if err != nil {
		return File{}, errors.Join(err, result.RemoveUnregistered(ctx))
	}
	return result, nil
}

func availableCopyName(ctx context.Context, folderID int64, name string) (string, error) {
	siblings := LibraryFiles(ctx).WhereEq("folder_id", folderID)
	exists, err := siblings.WhereRaw("lower(name) = lower(?)", name).Exists(ctx)
	if !exists || err != nil {
		return name, err
	}
	extension := path.Ext(name)
	stem := []rune(strings.TrimSuffix(name, extension))
	maxStem := maxFileName - utf8.RuneCountInString(extension) - len("-10000")
	if maxStem < 1 {
		return "", invalidFile(ctx, "name", "Scegli un nome diverso per la copia.", "Choose a different name for the copy.")
	}
	prefix := string(stem[:min(len(stem), maxStem)]) + "-"
	names, err := siblings.WhereRaw("strpos(lower(name), lower(?)) = 1", prefix).Pluck[string](ctx, "name")
	if err != nil {
		return "", err
	}
	used := make(map[string]bool, len(names))
	for _, name := range names {
		used[strings.ToLower(name)] = true
	}
	for number := 2; number <= 10000; number++ {
		candidate := fmt.Sprintf("%s%d%s", prefix, number, extension)
		if !used[strings.ToLower(candidate)] {
			return candidate, nil
		}
	}
	return "", invalidFile(ctx, "name", "Scegli un nome diverso per la copia.", "Choose a different name for the copy.")
}

func invalidFile(ctx context.Context, field, italian, english string) error {
	var invalid validation.Errors
	invalid.Add(field, adminlocale.Text(ctx, italian, english))
	return &web.InputError{Fields: invalid}
}
