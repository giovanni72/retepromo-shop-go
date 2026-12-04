package shopmodules

import (
	"crypto/ed25519"
	"errors"
	"io"
	"os"
	"path/filepath"

	"app/internal/diskatomic"
)

func StagePackage(root string, archive io.Reader, expected string, signers []ed25519.PublicKey) (string, Verified, error) {
	stage, err := os.MkdirTemp(root, ".stage-module-")
	if err != nil {
		return "", Verified{}, err
	}
	info, err := extractPackage(stage, archive, expected, signers)
	if err != nil {
		_ = os.RemoveAll(stage)
		return "", Verified{}, err
	}
	return stage, info, nil
}

func extractPackage(stage string, archive io.Reader, expected string, signers []ed25519.PublicKey) (Verified, error) {
	file, err := os.OpenFile(filepath.Join(stage, Executable), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return Verified{}, err
	}
	var info Verified
	if signers == nil {
		info, err = Verify(archive, file, expected)
	} else {
		info, err = VerifySigned(archive, file, expected, signers)
	}
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return Verified{}, err
	}
	file, err = os.OpenFile(filepath.Join(stage, ManifestFile), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Verified{}, err
	}
	_, err = file.Write(info.Raw)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return Verified{}, err
	}
	if _, err := VerifyDirectory(stage); err != nil {
		return Verified{}, err
	}
	return info, nil
}

func CheckPackage(stage string, info Verified, entry Entry) error {
	if err := VerifyDescriptor(stage, info.Descriptor); err != nil {
		return err
	}
	if !entry.Enabled || entry.Settings == nil {
		return nil
	}
	env, err := SettingsEnv(entry)
	if err != nil {
		return err
	}
	return VerifySettings(stage, env, entry.Settings.Policy)
}

func PublishPackage(root, stage string, entry Entry) error {
	if err := diskatomic.SyncDir(stage); err != nil {
		return err
	}
	if err := diskatomic.RenameNew(stage, Directory(root, entry)); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return err
		}
		if _, err := VerifyEntry(root, entry); err != nil {
			return err
		}
	}
	return diskatomic.SyncDir(filepath.Join(root, entry.ID))
}
