package media

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/db"
)

var (
	ErrNotInTrash = errors.New("file fuori dal cestino")
	ErrInUse      = errors.New("immagine assegnata")
	ErrPurgeDisk  = errors.New("eliminazione fisica incompleta")
)

func PurgeTrashed(ctx context.Context, id int64, authorize func(context.Context) error) error {
	return purgeTrashed(ctx, id, nil, authorize)
}

func purgeTrashed(ctx context.Context, id int64, cutoff *time.Time, authorize func(context.Context) error) error {
	target, err := db.TransactionValue(ctx, func(ctx context.Context) (File, error) {
		if authorize != nil {
			if err := authorize(ctx); err != nil {
				return File{}, err
			}
		}
		file, err := LibraryFiles(ctx).LockForUpdate().Find[File](ctx, id)
		if err != nil {
			return File{}, err
		}
		if file.TrashedAt == nil || (cutoff != nil && file.TrashedAt.After(*cutoff)) {
			return File{}, ErrNotInTrash
		}
		used, err := Used(ctx, id)
		if err != nil {
			return File{}, err
		}
		if used {
			return File{}, ErrInUse
		}
		// Commit this marker before touching storage so an interrupted purge cannot be restored.
		_, err = LibraryFiles(ctx).WhereEq("id", id).Update(ctx, db.Values{"purging": true})
		return file, err
	})
	if err != nil {
		return err
	}
	if err := target.DeleteContent(ctx); err != nil {
		return errors.Join(ErrPurgeDisk, err)
	}
	_, err = LibraryFiles(ctx).WhereEq("id", id).WhereEq("purging", true).Delete(ctx)
	return err
}
