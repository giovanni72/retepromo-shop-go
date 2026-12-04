package main

import (
	"archive/tar"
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
	"slices"
	"strings"

	"app/internal/buildidentity"
	"app/internal/diskatomic"
)

type source struct {
	fileEntry
	open func() (io.ReadCloser, error)
}

func pack(project, app, recovery, output, version string, private ed25519.PrivateKey) (verification, error) {
	root, err := os.OpenRoot(project)
	if err != nil {
		return verification{}, fmt.Errorf("apertura del progetto: %w", err)
	}
	defer root.Close()
	inputs, err := assetSources(root)
	if err != nil {
		return verification{}, err
	}
	info := manifest{Format: 1, Product: product, Version: version}
	for _, bin := range []struct {
		path, name string
		identity   *buildidentity.Identity
	}{{app, appFile, &info.App}, {recovery, recoveryFile, &info.Recovery}} {
		file, err := regularFile(bin.path)
		if err != nil {
			return verification{}, fmt.Errorf("apertura di %s: %w", bin.name, err)
		}
		*bin.identity, err = buildidentity.Read(file)
		file.Close()
		if err != nil {
			return verification{}, fmt.Errorf("metadati Go assenti in %s", bin.name)
		}
		inputs = append(inputs, source{fileEntry: fileEntry{Path: bin.name}, open: func() (io.ReadCloser, error) {
			return regularFile(bin.path)
		}})
	}
	if !compatible(info.App, info.Recovery) {
		return verification{}, errors.New("Compila i due binari dallo stesso sorgente e per la stessa piattaforma.")
	}
	slices.SortFunc(inputs, func(a, b source) int { return strings.Compare(a.Path, b.Path) })
	for i := range inputs {
		if err := identify(&inputs[i]); err != nil {
			return verification{}, fmt.Errorf("lettura di %s: %w", inputs[i].Path, err)
		}
		info.Files = append(info.Files, inputs[i].fileEntry)
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return verification{}, err
	}
	if _, err := parseManifest(raw); err != nil {
		return verification{}, err
	}
	parent := filepath.Dir(output)
	archive, err := os.CreateTemp(parent, ".shop-release-")
	if err != nil {
		return verification{}, err
	}
	defer archive.Close()
	defer os.Remove(archive.Name())
	err = writeArchive(archive, raw, ed25519.Sign(private, raw), inputs)
	if err == nil {
		err = archive.Sync()
	}
	if err = errors.Join(err, archive.Close()); err != nil {
		return verification{}, err
	}
	verified, err := verifyArchive(archive.Name(), private.Public().(ed25519.PublicKey), "")
	if err != nil {
		return verification{}, err
	}
	if err := diskatomic.RenameNew(archive.Name(), output); err != nil {
		return verification{}, fmt.Errorf("pubblicazione nel nuovo percorso: %w", err)
	}
	if err := diskatomic.SyncDir(parent); err != nil {
		return verification{}, fmt.Errorf("archivio pubblicato, sincronizzazione della directory fallita: %w", err)
	}
	return verified, nil
}

func regularFile(path string) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("atteso un file regolare")
	}
	return os.Open(path)
}

func identify(s *source) error {
	file, err := s.open()
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(file, fileLimit+1))
	if err != nil || size > fileLimit {
		return errors.New("file illeggibile o troppo grande")
	}
	s.Size, s.SHA256 = size, hex.EncodeToString(hash.Sum(nil))
	return nil
}

func writeArchive(output io.Writer, raw, sig []byte, inputs []source) (err error) {
	compressed := gzip.NewWriter(output)
	archive := tar.NewWriter(compressed)
	defer func() { err = errors.Join(err, archive.Close(), compressed.Close()) }()
	for _, item := range []struct {
		name string
		data []byte
	}{{releaseFile, raw}, {signatureFile, sig}} {
		if err := writeHeader(archive, item.name, int64(len(item.data))); err != nil {
			return err
		}
		if _, err := archive.Write(item.data); err != nil {
			return err
		}
	}
	for _, input := range inputs {
		if err := writeHeader(archive, input.Path, input.Size); err != nil {
			return err
		}
		file, err := input.open()
		if err != nil {
			return err
		}
		digest, err := buildidentity.Digest(io.TeeReader(file, archive))
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
		if digest != input.SHA256 {
			return fmt.Errorf("%s è cambiato durante la creazione del pacchetto", input.Path)
		}
	}
	return nil
}

func writeHeader(archive *tar.Writer, name string, size int64) error {
	return archive.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: modeFor(name), Size: size, Format: tar.FormatUSTAR})
}

func assetSources(root *os.Root) ([]source, error) {
	client, err := root.Open(clientFile)
	if err != nil {
		return nil, errors.New("Asset browser assenti. Esegui npm run build:ssr.")
	}
	raw, err := io.ReadAll(io.LimitReader(client, assetsLimit+1))
	client.Close()
	if err != nil || len(raw) > assetsLimit {
		return nil, errors.New("Manifest degli asset browser illeggibile o troppo grande.")
	}
	files, err := clientAssets(raw)
	if err != nil {
		return nil, err
	}
	files["public/favicon.ico"], files["LICENSE.md"], files[ssrMain], files[ssrManifest] = true, true, true, true
	if err := fs.WalkDir(root.FS(), "bootstrap/ssr/assets", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && pathAllowed(path) {
			files[path] = true
		}
		return nil
	}); err != nil {
		return nil, errors.New("Asset SSR assenti. Esegui npm run build:ssr.")
	}
	inputs := make([]source, 0, len(files)+2)
	for name := range files {
		inputs = append(inputs, source{fileEntry: fileEntry{Path: name}, open: func() (io.ReadCloser, error) {
			info, err := root.Lstat(name)
			if err != nil || !info.Mode().IsRegular() {
				return nil, errors.New("atteso un file regolare")
			}
			return root.Open(name)
		}})
	}
	return append(inputs, literal(clientFile, raw), literal(ssrPackage, []byte("{\"type\":\"module\",\"private\":true}\n"))), nil
}

func literal(name string, data []byte) source {
	return source{fileEntry: fileEntry{Path: name}, open: func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}}
}

func clientAssets(raw []byte) (map[string]bool, error) {
	var entries map[string]struct {
		File    string   `json:"file"`
		CSS     []string `json:"css"`
		Assets  []string `json:"assets"`
		Imports []string `json:"imports"`
		Dynamic []string `json:"dynamicImports"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil || entries["resources/js/app.ts"].File == "" || entries["resources/css/app.css"].File == "" {
		return nil, errors.New("Manifest degli asset browser incompleto o non valido.")
	}
	files := map[string]bool{}
	for _, entry := range entries {
		for _, group := range [][]string{entry.Imports, entry.Dynamic} {
			for _, reference := range group {
				if _, exists := entries[reference]; !exists {
					return nil, errors.New("Il manifest degli asset browser punta a un modulo mancante.")
				}
			}
		}
		for _, group := range [][]string{{entry.File}, entry.CSS, entry.Assets} {
			for _, name := range group {
				path := "public/build/" + name
				if !strings.HasPrefix(name, "assets/") || !pathAllowed(path) {
					return nil, errors.New("Il manifest browser contiene il percorso di un asset non consentito.")
				}
				files[path] = true
			}
		}
	}
	return files, nil
}
