package main

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"

	"app/internal/buildidentity"
)

func verifyDirectory(directory string, key ed25519.PublicKey) (verification, error) {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return verification{}, errors.New("Directory della release assente o accessibile in scrittura a terzi.")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return verification{}, err
	}
	defer root.Close()
	raw, err := smallFile(root, releaseFile, assetsLimit)
	if err != nil {
		return verification{}, err
	}
	signature, err := smallFile(root, signatureFile, ed25519.SignatureSize)
	if err != nil {
		return verification{}, err
	}
	release, err := signedManifest(raw, signature, key)
	if err != nil {
		return verification{}, err
	}
	if err := verifyFiles(root, release); err != nil {
		return verification{}, err
	}
	browser, err := smallFile(root, clientFile, assetsLimit)
	if err != nil {
		return verification{}, err
	}
	if err := verifyAssetSet(release, browser); err != nil {
		return verification{}, err
	}
	result := describe(release, raw)
	result.Path = directory
	return result, nil
}

func singleFile(root *os.Root, name string) (*os.File, int64, error) {
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != fs.FileMode(modeFor(name)) {
		return nil, 0, fmt.Errorf("file mancante, di tipo inatteso o con permessi diversi: %s", name)
	}
	file, err := root.Open(name)
	return file, info.Size(), err
}

func smallFile(root *os.Root, name string, limit int64) ([]byte, error) {
	file, size, err := singleFile(root, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if size <= 0 || size > limit {
		return nil, fmt.Errorf("dimensione non valida: %s", name)
	}
	data, err := io.ReadAll(io.LimitReader(file, size+1))
	if err != nil || int64(len(data)) != size {
		return nil, fmt.Errorf("impossibile verificare %s", name)
	}
	return data, nil
}

func verifyFiles(root *os.Root, release manifest) error {
	expected := make(map[string]fileEntry, len(release.Files))
	directories := map[string]bool{".": true}
	for _, entry := range release.Files {
		expected[entry.Path] = entry
		for dir := path.Dir(entry.Path); !directories[dir]; dir = path.Dir(dir) {
			directories[dir] = true
		}
	}
	err := fs.WalkDir(root.FS(), ".", func(name string, item fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if item.IsDir() {
			info, err := item.Info()
			if err != nil || !directories[name] || info.Mode().Perm()&0o022 != 0 {
				return fmt.Errorf("directory inattesa o accessibile in scrittura a terzi: %s", name)
			}
			return nil
		}
		if name == releaseFile || name == signatureFile {
			return nil
		}
		entry, exists := expected[name]
		if !exists {
			return fmt.Errorf("file estraneo alla release: %s", name)
		}
		if err := verifyFile(root, entry); err != nil {
			return err
		}
		delete(expected, name)
		return nil
	})
	if err == nil && len(expected) != 0 {
		return errors.New("La directory non contiene tutti i file firmati.")
	}
	return err
}

func verifyFile(root *os.Root, entry fileEntry) error {
	file, size, err := singleFile(root, entry.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	digest, err := buildidentity.Digest(io.LimitReader(file, entry.Size+1))
	if err != nil || size != entry.Size || digest != entry.SHA256 {
		return fmt.Errorf("contenuto non verificato: %s", entry.Path)
	}
	return nil
}
