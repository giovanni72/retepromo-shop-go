// Package mediaquota serializes private media writes with changes to the shop limit.
package mediaquota

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

const MiB int64 = 1 << 20
const MaxMiB = 100000000

var ErrFull = errors.New("Quota media insufficiente. Elimina definitivamente file dal cestino o richiedi più spazio.")
var ErrPolicy = errors.New("Quota media non verificabile. Riprova o contatta il gestore del negozio.")

func Directory(root string) string { return filepath.Join(filepath.Dir(root), "media-quota") }

// The directory inode stays stable across atomic replacements of the limit file.
// Every app and worker opens its own descriptor, including inside the read-only mount.
func Lock(ctx context.Context, root string) (*os.File, error) {
	dir := Directory(root)
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, ErrPolicy
	}
	f := os.NewFile(uintptr(fd), dir)
	for ctx.Err() == nil {
		err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			f.Close()
			return nil, ErrPolicy
		}
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Millisecond):
		}
	}
	f.Close()
	return nil, ctx.Err()
}

func Init(ctx context.Context, root string, mib int64) error {
	dir := Directory(root)
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	lock, err := Lock(ctx, root)
	if err != nil {
		return err
	}
	defer lock.Close()
	counter, err := openCounter(root, unix.O_WRONLY|unix.O_CREAT)
	if err != nil {
		return err
	}
	counter.Close()
	return Set(lock, mib)
}

func Set(lock *os.File, mib int64) error {
	if mib < 0 || mib > MaxMiB {
		return ErrPolicy
	}
	if err := Invalidate(filepath.Join(filepath.Dir(lock.Name()), "media")); err != nil {
		return err
	}
	file, err := os.CreateTemp(lock.Name(), ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(strconv.FormatInt(mib, 10))
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(lock.Name(), "limit"))
}

func Limit(lock *os.File) (int64, error) {
	raw, err := os.ReadFile(filepath.Join(lock.Name(), "limit"))
	if err != nil {
		return 0, ErrPolicy
	}
	n, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || n < 0 || n > MaxMiB {
		return 0, ErrPolicy
	}
	return n * MiB, nil
}

func Usage(ctx context.Context, root string) (int64, error) {
	var used int64
	err := filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return ErrPolicy
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		used += info.Size()
		return nil
	})
	return used, err
}
