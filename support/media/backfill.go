package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"

	"go.laravel.com/db"
	"go.laravel.com/storage"
)

func BackfillResponsive(ctx context.Context, id int64) (int, error) {
	if id > 0 {
		return maintainResponsive(ctx, id, MaintenanceRebuild)
	}
	rows := Images.WhereNull("trashed_at").WhereEq("purging", false).WhereEq("responsive_format", "").Select("id")
	var count, failed int
	var firstError error
	for file, err := range rows.LazyByID[File](ctx, 50, "id") {
		if err != nil {
			return count, errors.Join(err, firstError)
		}
		built, err := maintainResponsive(ctx, file.ID, "")
		if err != nil {
			failed++
			if firstError == nil {
				firstError = fmt.Errorf("media %d: %w", file.ID, err)
			}
		}
		count += built
	}
	if failed > 0 {
		return count, fmt.Errorf("%d immagini da riprovare, primo errore: %w", failed, firstError)
	}
	return count, nil
}

func maintainResponsive(ctx context.Context, id int64, kind MaintenanceKind) (int, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (int, error) {
		file, err := Images.WhereNull("trashed_at").WhereEq("purging", false).LockForUpdate().Find[File](ctx, id)
		if errors.Is(err, sql.ErrNoRows) && kind == "" {
			return 0, nil
		}
		if err != nil {
			return 0, err
		}
		var missing map[string]bool
		if file.ResponsiveFormat != "" {
			switch kind {
			case "":
				return 0, nil
			case MaintenanceRepair:
				missing, err = invalidCopies(ctx, file)
				if err != nil || len(missing) == 0 {
					return 0, err
				}
			}
		}
		original, err := storage.Use(Disk).ReadStream(ctx, file.Original())
		if err != nil {
			return 0, err
		}
		defer original.Close()
		checked, copies, err := InspectImage(ctx, original, original.Size)
		if err != nil {
			return 0, err
		}
		if checked.Width != file.Width || checked.Height != file.Height || checked.ContentType != file.ContentType {
			return 0, errors.New("la sorgente non corrisponde ai metadati registrati")
		}
		if err := lockStorageKey(ctx, file.StorageKey); err != nil {
			return 0, err
		}
		if kind == MaintenanceClear {
			if err := storage.Use(Disk).DeleteDirectory(ctx, file.StorageKey+"/responsive-v1"); err != nil {
				return 0, err
			}
		}
		if missing != nil && file.ResponsiveFormat == checked.ResponsiveFormat {
			if !missing["thumbnail"] {
				copies.thumbnail = nil
			}
			for profile := range copies.profiles {
				if !missing[profile] {
					delete(copies.profiles, profile)
				}
			}
		}
		file.ResponsiveFormat = checked.ResponsiveFormat
		if err := copies.write(ctx, file); err != nil {
			return 0, err
		}
		_, err = Files.WhereEq("id", id).Update(ctx, db.Values{"responsive_format": file.ResponsiveFormat})
		if err != nil {
			return 0, err
		}
		return 1, nil
	})
}

func invalidCopies(ctx context.Context, file File) (map[string]bool, error) {
	missing := map[string]bool{}
	check := func(profile, path, format string, edge int) error {
		w, h := dimensions(file.Width, file.Height, edge)
		valid, err := validCopy(ctx, path, format, w, h)
		if err == nil && !valid {
			missing[profile] = true
		}
		return err
	}
	if err := check("thumbnail", file.Thumbnail(), "png", thumbnailSize); err != nil {
		return nil, err
	}
	for _, profile := range responsiveProfiles {
		if max(file.Width, file.Height) > profile.edge {
			if err := check(profile.name, file.responsivePath(profile.name), file.ResponsiveFormat, profile.edge); err != nil {
				return nil, err
			}
		}
	}
	return missing, nil
}

func validCopy(ctx context.Context, path, format string, width, height int) (bool, error) {
	stream, err := storage.Use(Disk).ReadStream(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer stream.Close()
	if stream.Size < 1 || stream.Size > MaxBytes {
		return false, nil
	}
	config, codec, err := image.DecodeConfig(stream)
	if err != nil || codec != format || config.Width != width || config.Height != height {
		return false, nil
	}
	if _, err := stream.Seek(0, io.SeekStart); err != nil {
		return false, err
	}
	_, _, err = image.Decode(stream)
	return err == nil, nil
}
