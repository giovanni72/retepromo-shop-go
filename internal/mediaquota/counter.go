package mediaquota

import (
	"context"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// A stable file can be mounted writable without exposing the policy directory.
func CounterPath(root string) string { return filepath.Join(filepath.Dir(root), "media-usage") }

func openCounter(root string, flags int) (*os.File, error) {
	path := CounterPath(root)
	fd, err := unix.Open(path, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0600)
	if err != nil {
		return nil, ErrPolicy
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		f.Close()
		return nil, ErrPolicy
	}
	return f, nil
}

type count struct {
	bytes   int64
	scanned int64
}

// A partial record is a cache miss. The scan deadline never slides on writes.
func cached(root string) (count, bool) {
	f, err := openCounter(root, unix.O_RDONLY)
	if err != nil {
		return count{}, false
	}
	defer f.Close()
	var raw [28]byte
	if _, err := io.ReadFull(f, raw[:]); err != nil || crc32.ChecksumIEEE(raw[:24]) != binary.LittleEndian.Uint32(raw[24:]) {
		return count{}, false
	}
	info, err := os.Stat(root)
	if err != nil || uint64(info.ModTime().UnixNano()) != binary.LittleEndian.Uint64(raw[16:]) {
		return count{}, false
	}
	c := count{int64(binary.LittleEndian.Uint64(raw[:])), int64(binary.LittleEndian.Uint64(raw[8:]))}
	age := time.Since(time.Unix(0, c.scanned))
	return c, c.bytes >= 0 && age >= 0 && age < time.Hour
}

// All counter operations run under the same per-shop lock as the limit.
func Invalidate(root string) error {
	f, err := openCounter(root, unix.O_WRONLY)
	if err != nil {
		return err
	}
	defer f.Close()
	if f.Truncate(0) != nil {
		return ErrPolicy
	}
	return nil
}

// The media operation already succeeded. An empty or short record simply
// forces the next writer to measure the directory again.
func (c count) store(root string) {
	info, err := os.Stat(root)
	if err != nil {
		return
	}
	f, err := openCounter(root, unix.O_WRONLY)
	if err != nil {
		return
	}
	defer f.Close()
	var raw [28]byte
	binary.LittleEndian.PutUint64(raw[:], uint64(c.bytes))
	binary.LittleEndian.PutUint64(raw[8:], uint64(c.scanned))
	binary.LittleEndian.PutUint64(raw[16:], uint64(info.ModTime().UnixNano()))
	binary.LittleEndian.PutUint32(raw[24:], crc32.ChecksumIEEE(raw[:24]))
	_, _ = f.Write(raw[:])
}

type Space struct {
	Used  int64 `json:"used"`
	Limit int64 `json:"limit"`
}

// Read takes both values under the caller's shop lock.
func Read(ctx context.Context, root string, lock *os.File) (*Space, error) {
	limit, err := Limit(lock)
	if err != nil {
		return nil, err
	}
	used, err := Current(ctx, root)
	if err != nil {
		return nil, err
	}
	return &Space{Used: used, Limit: limit}, nil
}

// Current returns the last reconciled total plus subsequent changes under the shop lock.
func Current(ctx context.Context, root string) (int64, error) {
	if c, ok := cached(root); ok {
		return c.bytes, nil
	}
	return Recount(ctx, root)
}

func Recount(ctx context.Context, root string) (int64, error) {
	if err := Invalidate(root); err != nil {
		return 0, err
	}
	used, err := Usage(ctx, root)
	if err != nil {
		return 0, err
	}
	count{used, time.Now().UnixNano()}.store(root)
	return used, nil
}

// Apply invalidates before the first mutation. A failed or interrupted batch
// must never leave the old total available to another worker.
func Apply(ctx context.Context, root string, limit, delta int64, write func() error) error {
	c, ok := cached(root)
	// Unlimited shops only start tracking after a dashboard has requested usage.
	if limit > 0 && !ok && delta > 0 {
		used, err := Recount(ctx, root)
		if err != nil {
			return ErrPolicy
		}
		c, ok = count{used, time.Now().UnixNano()}, true
	}
	if limit > 0 && delta > 0 && delta > limit-c.bytes {
		return ErrFull
	}
	if err := Invalidate(root); err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	if ok && c.bytes+delta >= 0 {
		c.bytes += delta
		c.store(root)
	}
	return nil
}
