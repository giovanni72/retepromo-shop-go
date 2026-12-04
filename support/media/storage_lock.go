package media

import (
	"context"
	"errors"
	"os"

	"go.laravel.com/config"
	"go.laravel.com/db"
)

func openMediaRoot(ctx context.Context) (*os.Root, error) {
	disk, local := config.From(ctx).Filesystems.Disks[Disk].(config.LocalDisk)
	if !local {
		return nil, errors.New("l’operazione richiede lo storage locale della libreria")
	}
	return os.OpenRoot(disk.Root)
}

// Keep PostgreSQL's lock until the transaction publishes the metadata for this key.
func lockStorageKey(ctx context.Context, key string) error {
	_, err := db.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(?, 1835365481))", key)
	return err
}

func tryStorageKey(ctx context.Context, key string) (bool, error) {
	return db.SelectOne[bool](ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended(?, 1835365481))", key)
}
