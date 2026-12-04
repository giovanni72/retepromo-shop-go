package releasecontrol

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"app/internal/diskatomic"
	"app/internal/releaseagent"
	"app/internal/releasefeed"
)

const (
	InstallPreparing = "preparing"
	InstallChecking  = "checking"
	InstallComplete  = "complete"
	installJournal   = "first-install.json"
	installLock      = "first-install.lock"
)

type Installation struct {
	Phase        string  `json:"phase"`
	Target       Release `json:"target"`
	ConfigSHA256 string  `json:"config_sha256"`
}

func AcquireInstallation(root string) (*os.File, error) {
	return acquire(root, installLock, true, true)
}

func LoadInstallation(root string) (Installation, error) {
	name := filepath.Join(root, installJournal)
	info, err := os.Lstat(name)
	if err != nil {
		return Installation{}, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return Installation{}, errors.New("registro della prima installazione non privato o non regolare")
	}
	file, err := os.Open(name)
	if err != nil {
		return Installation{}, err
	}
	defer file.Close()
	var install Installation
	if releaseagent.Decode(file, &install) != nil || !install.valid() {
		return Installation{}, errors.New("registro della prima installazione non valido")
	}
	return install, nil
}

func SaveInstallation(root string, install Installation) error {
	if !install.valid() {
		return errors.New("fase della prima installazione non valida")
	}
	file, err := os.CreateTemp(root, ".first-install-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(install)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filepath.Join(root, installJournal)); err != nil {
		return err
	}
	return diskatomic.SyncDir(root)
}

func CheckInstallation(root string, required bool) error {
	install, err := LoadInstallation(root)
	if errors.Is(err, os.ErrNotExist) && !required {
		if _, lockErr := os.Lstat(filepath.Join(root, installLock)); errors.Is(lockErr, os.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return err
	}
	switch install.Phase {
	case InstallComplete:
		return nil
	case InstallChecking:
		lease, err := acquire(root, installLock, false, false)
		if errors.Is(err, ErrBusy) {
			return nil
		}
		if lease != nil {
			lease.Close()
		}
		// The installer may commit while the guard is checking the lease.
		committed, err := LoadInstallation(root)
		if err == nil && committed.Phase == InstallComplete {
			return nil
		}
	}
	return errors.New("avvio sospeso dalla prima installazione incompleta")
}

func InstallationComplete(root string) bool {
	install, err := LoadInstallation(root)
	if errors.Is(err, os.ErrNotExist) {
		_, lockErr := os.Lstat(filepath.Join(root, installLock))
		return errors.Is(lockErr, os.ErrNotExist)
	}
	return err == nil && install.Phase == InstallComplete
}

func (i Installation) valid() bool {
	return i.Target.valid() && releasefeed.ValidDigest(i.ConfigSHA256) &&
		(i.Phase == InstallPreparing || i.Phase == InstallChecking || i.Phase == InstallComplete)
}
