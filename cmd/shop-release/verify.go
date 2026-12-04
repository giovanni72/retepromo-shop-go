package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"app/internal/buildidentity"
	"app/internal/diskatomic"
	"app/internal/releasefeed"
)

func stageRelease(archive, target string, key ed25519.PublicKey, expected *releasefeed.Verified) error {
	verified, err := prepareRelease(archive, target, key, expected)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(verified)
}

func prepareRelease(archive, target string, key ed25519.PublicKey, expected *releasefeed.Verified) (verification, error) {
	info, err := os.Lstat(target)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0o022 != 0 {
		return verification{}, errors.New("Serve una directory release esistente, senza scrittura per gruppo e altri.")
	}
	scratch, err := os.MkdirTemp(target, ".stage-")
	if err != nil {
		return verification{}, err
	}
	defer os.RemoveAll(scratch)
	verified, artifact, err := inspectArchive(archive, key, scratch)
	if err != nil {
		return verification{}, err
	}
	if expected != nil {
		recorded, found := expected.Find(artifact.Platform)
		// The download may have been renamed locally. The signed name identifies the distribution asset.
		artifact.Asset = recorded.Asset
		if !found || recorded != artifact || expected.Version != verified.Version || expected.Revision != verified.Build.Revision || expected.Dirty != verified.Build.Dirty {
			return verification{}, errors.New("Il pacchetto non corrisponde alla distribuzione firmata.")
		}
	}
	if err := filepath.WalkDir(scratch, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.IsDir() {
			return os.Chmod(path, 0o755)
		}
		return err
	}); err != nil {
		return verification{}, err
	}
	if err := diskatomic.SyncTreeDirectories(scratch); err != nil {
		return verification{}, err
	}
	name := verified.Version + "-" + verified.Build.OS + "-" + verified.Build.Arch + "-" + verified.SHA256[:16]
	destination := filepath.Join(target, name)
	if err := diskatomic.RenameNew(scratch, destination); err != nil {
		return verification{}, fmt.Errorf("installazione nella directory candidata: %w", err)
	}
	if err := diskatomic.SyncDir(target); err != nil {
		return verification{}, fmt.Errorf("candidato estratto, sincronizzazione della directory fallita: %w", err)
	}
	verified.Path = destination
	return verified, nil
}

func verifyArchive(path string, key ed25519.PublicKey, target string) (verification, error) {
	info, _, err := inspectArchive(path, key, target)
	return info, err
}

func inspectArchive(path string, key ed25519.PublicKey, target string) (verification, releasefeed.Artifact, error) {
	file, err := regularFile(path)
	if err != nil {
		return verification{}, releasefeed.Artifact{}, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || stat.Size() > releasefeed.MaxArtifact {
		return verification{}, releasefeed.Artifact{}, errors.New("Dimensione dell’archivio non valida.")
	}
	hash := sha256.New()
	info, err := verifyStream(io.TeeReader(file, hash), key, target)
	if err != nil {
		return verification{}, releasefeed.Artifact{}, err
	}
	return info, releasefeed.Artifact{Platform: info.Build.OS + "/" + info.Build.Arch, Asset: filepath.Base(path), Size: stat.Size(),
		SHA256: hex.EncodeToString(hash.Sum(nil)), ManifestSHA256: info.SHA256, BinarySHA256: info.BinarySHA256}, nil
}

func verifyStream(source io.Reader, key ed25519.PublicKey, target string) (verification, error) {
	input := bufio.NewReader(source)
	compressed, err := gzip.NewReader(input)
	if err != nil {
		return verification{}, errors.New("Archivio gzip non valido.")
	}
	defer compressed.Close()
	compressed.Multistream(false)
	archive := tar.NewReader(io.LimitReader(compressed, totalLimit+(64<<20)))
	raw, err := metadata(archive, releaseFile, assetsLimit)
	if err != nil {
		return verification{}, err
	}
	signature, err := metadata(archive, signatureFile, ed25519.SignatureSize)
	if err != nil {
		return verification{}, errors.New("Firma della release non valida per la chiave attendibile.")
	}
	info, err := signedManifest(raw, signature, key)
	if err != nil {
		return verification{}, err
	}
	if target != "" && (info.App.OS != runtime.GOOS || info.App.Arch != runtime.GOARCH) {
		return verification{}, errors.New("La release è destinata a una piattaforma diversa.")
	}
	if err := verifyPayload(archive, info, target); err != nil {
		return verification{}, err
	}
	if _, err := archive.Next(); err != io.EOF {
		return verification{}, errors.New("L’archivio contiene dati oltre il contenuto firmato.")
	}
	var extra [1]byte
	if _, err := io.ReadFull(compressed, extra[:]); err != io.EOF {
		return verification{}, errors.New("Chiusura o checksum gzip non valido.")
	}
	if _, err := input.Peek(1); err != io.EOF {
		return verification{}, errors.New("L’archivio contiene dati dopo lo stream gzip.")
	}
	if target != "" {
		if err := writeStaged(target, releaseFile, bytes.NewReader(raw)); err != nil {
			return verification{}, err
		}
		if err := writeStaged(target, signatureFile, bytes.NewReader(signature)); err != nil {
			return verification{}, err
		}
		if err := verifyStagedBinaries(target, info); err != nil {
			return verification{}, err
		}
	}
	return describe(info, raw), nil
}

func signedManifest(raw, signature []byte, key ed25519.PublicKey) (manifest, error) {
	if !ed25519.Verify(key, raw, signature) {
		return manifest{}, errors.New("Firma della release non valida per la chiave attendibile.")
	}
	return parseManifest(raw)
}

func describe(info manifest, raw []byte) verification {
	digest := sha256.Sum256(raw)
	result := verification{Version: info.Version, Build: info.App, SHA256: hex.EncodeToString(digest[:]), Files: len(info.Files)}
	for _, entry := range info.Files {
		if entry.Path == appFile {
			result.BinarySHA256 = entry.SHA256
			break
		}
	}
	return result
}

func metadata(archive *tar.Reader, name string, limit int64) ([]byte, error) {
	header, err := archive.Next()
	if err != nil || !regularHeader(header, name) || header.Size <= 0 || header.Size > limit {
		return nil, errors.New("Intestazione del pacchetto non valida.")
	}
	return io.ReadAll(archive)
}

func regularHeader(header *tar.Header, name string) bool {
	return header.Typeflag == tar.TypeReg && header.Name == name && header.Linkname == "" &&
		header.Format == tar.FormatUSTAR && header.Mode == modeFor(name)
}

func verifyPayload(archive *tar.Reader, info manifest, target string) error {
	var browser bytes.Buffer
	for _, entry := range info.Files {
		header, err := archive.Next()
		if err != nil || !regularHeader(header, entry.Path) || header.Size != entry.Size {
			return fmt.Errorf("voce del pacchetto diversa dal manifest: %s", entry.Path)
		}
		witness := sha256.New()
		var file io.Reader = io.TeeReader(archive, witness)
		if entry.Path == clientFile {
			if entry.Size > assetsLimit {
				return errors.New("Manifest degli asset browser troppo grande.")
			}
			file = io.TeeReader(file, &browser)
		}
		if target != "" {
			err = writeStaged(target, entry.Path, file)
		} else {
			_, err = io.Copy(io.Discard, file)
		}
		if err != nil || hex.EncodeToString(witness.Sum(nil)) != entry.SHA256 {
			return fmt.Errorf("contenuto non verificato: %s", entry.Path)
		}
	}
	return verifyAssetSet(info, browser.Bytes())
}

func verifyAssetSet(info manifest, browser []byte) error {
	assets, err := clientAssets(browser)
	if err != nil {
		return err
	}
	for _, entry := range info.Files {
		if strings.HasPrefix(entry.Path, "public/build/assets/") && !assets[entry.Path] {
			return errors.New("Il pacchetto contiene asset browser estranei al manifest.")
		}
		delete(assets, entry.Path)
	}
	if len(assets) != 0 {
		return errors.New("Nel pacchetto mancano gli asset indicati dal manifest browser.")
	}
	return nil
}

func writeStaged(target, name string, data io.Reader) (err error) {
	path := filepath.Join(target, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if _, err := io.Copy(file, data); err != nil {
		return err
	}
	if err := file.Chmod(fs.FileMode(modeFor(name))); err != nil {
		return err
	}
	return file.Sync()
}

func verifyStagedBinaries(target string, info manifest) error {
	for name, expected := range map[string]buildidentity.Identity{appFile: info.App, recoveryFile: info.Recovery} {
		file, err := os.Open(filepath.Join(target, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		actual, err := buildidentity.Read(file)
		file.Close()
		if err != nil || actual != expected {
			return fmt.Errorf("identità del binario %s diversa dal manifest firmato", name)
		}
	}
	return nil
}
