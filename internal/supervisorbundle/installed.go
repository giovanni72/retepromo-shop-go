package supervisorbundle

import (
	"crypto/ed25519"
	"errors"
	"io"
	"io/fs"
	"os"

	"app/internal/buildidentity"
)

func VerifyInstalled(directory string, public ed25519.PublicKey) (Verified, error) {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return Verified{}, errors.New("directory del supervisore assente o scrivibile da terzi")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return Verified{}, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil || len(entries) != 3 {
		return Verified{}, errors.New("contenuto inatteso nella directory del supervisore")
	}
	raw, err := component(root, ManifestFile, manifestLimit)
	if err != nil {
		return Verified{}, err
	}
	signature, err := component(root, SignatureFile, ed25519.SignatureSize)
	if err != nil {
		return Verified{}, err
	}
	verified, err := verifyManifest(raw, signature, public)
	if err != nil {
		return Verified{}, err
	}
	stat, err := root.Lstat(EngineFile)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm() != 0o755 || stat.Size() != verified.Size {
		return Verified{}, errors.New("binario installato con tipo, dimensione o permessi inattesi")
	}
	file, err := root.Open(EngineFile)
	if err != nil {
		return Verified{}, err
	}
	defer file.Close()
	identity, err := buildidentity.Read(file)
	if err != nil || identity != verified.Engine {
		return Verified{}, errors.New("identità del binario installato diversa dal manifest firmato")
	}
	if err := copyEngine(file, io.Discard, verified.Manifest); err != nil {
		return Verified{}, err
	}
	return verified, nil
}

func component(root *os.Root, name string, maximum int64) ([]byte, error) {
	stat, err := root.Lstat(name)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm() != 0o644 || stat.Size() > maximum {
		return nil, errors.New("manifest o firma installata con tipo, dimensione o permessi inattesi")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err != nil || int64(len(data)) > maximum {
		return nil, errors.New("manifest o firma installata illeggibile")
	}
	return data, nil
}
