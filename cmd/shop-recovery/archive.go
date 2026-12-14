package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"strings"
	"time"
)

const (
	configurationFile = "configuration.env"
	databaseFile      = "database.dump"
	manifestFile      = "manifest.json"
	mediaDirectory    = "media"
)

type entry struct {
	Directory bool   `json:"directory,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	Size      int64  `json:"size,omitempty"`
}

type manifest struct {
	Format       int              `json:"format"`
	Created      time.Time        `json:"created_at"`
	Postgres     int              `json:"postgres_major"`
	Migrations   int              `json:"migrations"`
	MigrationSHA string           `json:"migration_sha256"`
	Entries      map[string]entry `json:"entries"`
}

func verifyArchive(ctx context.Context, dir string) (manifest, error) {
	return verifyDigest(ctx, dir, "")
}
func verifyDigest(ctx context.Context, dir, expected string) (manifest, error) {
	root, err := openDirectory(dir)
	if err != nil {
		return manifest{}, errors.New("Impossibile aprire la directory del backup.")
	}
	defer root.Close()
	info, err := root.Lstat(manifestFile)
	if err != nil || !privateFile(info) {
		return manifest{}, errors.New("Manifest del backup mancante o privo di permessi privati.")
	}
	data, err := root.ReadFile(manifestFile)
	if err != nil {
		return manifest{}, errors.New("Impossibile leggere il manifest del backup.")
	}
	if expected != "" && fmt.Sprintf("%x", sha256.Sum256(data)) != expected {
		return manifest{}, errors.New("Manifest diverso dalla copia registrata")
	}
	var recorded manifest
	if err := json.Unmarshal(data, &recorded); err != nil || recorded.Format != 1 || recorded.Created.IsZero() ||
		recorded.Entries[configurationFile].SHA256 == "" || recorded.Entries[databaseFile].Size <= 0 ||
		!recorded.Entries[mediaDirectory].Directory || recorded.Migrations == 0 || len(recorded.MigrationSHA) != 64 || recorded.Postgres < 10 {
		return manifest{}, errors.New("Manifest del backup incompleto o formato non riconosciuto.")
	}
	actual, err := index(ctx, dir)
	if err != nil || !maps.Equal(actual, recorded.Entries) {
		return manifest{}, errors.New("Il contenuto del backup non corrisponde al manifest.")
	}
	dump, err := root.Open(databaseFile)
	if err != nil {
		return manifest{}, errors.New("Impossibile aprire il dump PostgreSQL.")
	}
	defer dump.Close()
	if !dumpHeader(dump) {
		return manifest{}, errors.New("Il dump PostgreSQL non è nel formato previsto.")
	}
	return recorded, nil
}

func index(ctx context.Context, dir string) (map[string]entry, error) {
	root, err := openDirectory(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries := make(map[string]entry)
	err = fs.WalkDir(root.FS(), ".", func(name string, item fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := item.Info()
		if err != nil || info.Mode().Perm()&0o077 != 0 {
			return errors.New("Il backup richiede permessi privati.")
		}
		if name == "." || name == manifestFile {
			return nil
		}
		if name != configurationFile && name != databaseFile && name != mediaDirectory && !strings.HasPrefix(name, mediaDirectory+"/") {
			return errors.New("Il backup contiene file inattesi.")
		}
		if item.IsDir() {
			entries[name] = entry{Directory: true}
			return nil
		}
		if !privateFile(info) {
			return errors.New("Il backup contiene un elemento che non è un file regolare privato.")
		}
		value, err := fingerprint(ctx, root, name)
		if err == nil {
			entries[name] = value
		}
		return err
	})
	return entries, err
}

func privateFile(info fs.FileInfo) bool {
	return info.Mode().IsRegular() && info.Mode().Perm()&0o077 == 0
}

func dumpHeader(file io.Reader) bool {
	var header [5]byte
	_, err := io.ReadFull(file, header[:])
	return err == nil && string(header[:]) == "PGDMP"
}

func hasOriginals(entries map[string]entry, keys []string) bool {
	for _, key := range keys {
		if !fs.ValidPath(key) || key == "." || strings.Contains(key, "/") || entries[path.Join(mediaDirectory, key, "original")].Size <= 0 {
			return false
		}
	}
	return true
}
