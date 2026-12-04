package releasecontrol

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
)

const (
	RootEnv        = "RELEASE_CONTROL_ROOT"
	LeaseEnv       = "RELEASE_UPGRADE_FD"
	lockName       = "activation.lock"
	supervisorLock = "supervisor.lock"
)

var ErrBusy = errors.New("servizi applicativi o attivazione già in corso")

func Acquire(root string, exclusive, create bool) (*os.File, error) {
	return acquire(root, lockName, exclusive, create)
}

func AcquireSupervisor(root string) (*os.File, error) {
	return acquire(root, supervisorLock, true, true)
}

func acquire(root, name string, exclusive, create bool) (*os.File, error) {
	if !filepath.IsAbs(root) {
		return nil, errors.New("serve un percorso assoluto per il controllo delle release")
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return nil, errors.New("directory di controllo non disponibile o scrivibile da terzi")
	}
	name = filepath.Join(root, name)
	flags := os.O_RDONLY
	if exclusive {
		flags = os.O_RDWR
		if create {
			flags |= os.O_CREATE
		}
	}
	file, err := openLock(name, flags)
	if err != nil {
		return nil, err
	}
	if err := checkLock(file, name); err != nil {
		file.Close()
		return nil, err
	}
	if err := tryLock(file, exclusive); err != nil {
		file.Close()
		return nil, err
	}
	if create && exclusive {
		if err := file.Chmod(0o644); err != nil {
			file.Close()
			return nil, err
		}
	}
	return file, nil
}

func inherited(root, descriptor string) (*os.File, error) {
	fd, err := strconv.ParseUint(descriptor, 10, 31)
	if err != nil || fd != 3 {
		return nil, errors.New("lease di attivazione non valida")
	}
	file := os.NewFile(uintptr(fd), lockName)
	if file == nil {
		return nil, errors.New("lease di attivazione non disponibile")
	}
	if err := checkLock(file, filepath.Join(root, lockName)); err != nil {
		file.Close()
		return nil, err
	}
	if err := tryLock(file, true); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func checkLock(file *os.File, name string) error {
	actual, err := file.Stat()
	expected, pathErr := os.Lstat(name)
	if err != nil || pathErr != nil || !expected.Mode().IsRegular() || expected.Mode().Perm()&0o022 != 0 || !os.SameFile(expected, actual) {
		return errors.New("file di lock non valido")
	}
	return nil
}
