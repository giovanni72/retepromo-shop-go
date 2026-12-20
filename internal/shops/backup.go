package shops

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"app/internal/deploymentdb"
	"app/internal/diskatomic"
)

func BackupDatabase(ctx context.Context, dsn, dir string) (string, error) {
	return databaseCopy(ctx, dsn, dir, false)
}
func databaseCopy(ctx context.Context, dsn, dir string, registry bool) (string, error) {
	address, err := deploymentdb.Address(dsn, "shop-upgrade")
	if err != nil {
		return "", err
	}
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("directory backup non privata")
	}
	file, err := os.CreateTemp(dir, time.Now().UTC().Format("20060102T150405Z")+"-*.partial")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	args := []string{"--format=custom", "--quote-all-identifiers", "--no-password"}
	if registry {
		args = append(args, "--table=public.managed_*")
	}
	if err = deploymentdb.PostgresCommand(ctx, address, nil, file, "pg_dump", args...); err != nil {
		return "", err
	}
	if err = file.Sync(); err != nil {
		return "", err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if err = deploymentdb.PostgresCommand(ctx, nil, file, nil, "pg_restore", "--file="+os.DevNull); err != nil {
		return "", err
	}
	target := strings.TrimSuffix(file.Name(), ".partial") + ".dump"
	if err = diskatomic.RenameNew(file.Name(), target); err != nil {
		return "", err
	}
	return filepath.Base(target), diskatomic.SyncDir(dir)
}
