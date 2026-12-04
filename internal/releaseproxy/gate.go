package releaseproxy

import (
	"context"
	"errors"
	"os"

	"app/internal/diskatomic"
)

func (c *Config) Close(ctx context.Context) error {
	if c == nil {
		return nil
	}
	if err := c.removeMarker(); err != nil {
		return err
	}
	return c.VerifyClosed(ctx)
}

func (c *Config) Open(ctx context.Context, binary string) error {
	if c == nil {
		return nil
	}
	if err := c.Verify(ctx, binary); err != nil {
		return errors.Join(err, c.removeMarker())
	}
	if err := c.publishMarker(); err != nil {
		return errors.Join(err, c.removeMarker())
	}
	if err := c.verifyOpen(ctx); err != nil {
		return errors.Join(err, c.removeMarker())
	}
	return nil
}

func (c *Config) removeMarker() error {
	err := os.Remove(c.Marker())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return diskatomic.SyncDir(c.settings.GateDirectory)
}

func (c *Config) markerPresent() (bool, error) {
	info, err := os.Lstat(c.Marker())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, errors.New("marcatore pubblico del reverse proxy non regolare")
	}
	return true, nil
}

func (c *Config) publishMarker() error {
	file, err := os.CreateTemp(c.settings.GateDirectory, ".public-ready-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = file.Chmod(0o644)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), c.Marker()); err != nil {
		return err
	}
	return diskatomic.SyncDir(c.settings.GateDirectory)
}
