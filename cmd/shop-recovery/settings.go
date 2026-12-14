package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"

	"app/internal/deploymentdb"
)

type settings struct {
	expected string
	envPath  string
	values   map[string]string
	media    string
	db       *url.URL
}

func readSettings(path string) (settings, error) {
	file, err := canonicalPath(path)
	if err != nil {
		return settings{}, err
	}
	values, err := readEnvironment(file)
	if err != nil {
		return settings{}, err
	}
	if values["APP_KEY"] == "" {
		return settings{}, errors.New("Il file di configurazione deve contenere APP_KEY.")
	}
	root := values["CATALOG_MEDIA_ROOT"]
	if root == "" {
		root = "storage/app/private/catalog-media"
	}
	if !filepath.IsAbs(root) {
		root = filepath.Join(filepath.Dir(file), root)
	}
	media, err := canonicalPath(root)
	if err != nil {
		return settings{}, err
	}
	if !separate(file, media) {
		return settings{}, errors.New("La configurazione deve essere separata dall’archivio immagini.")
	}
	database := values["DB_WRITE_URL"]
	if database == "" {
		database = values["DATABASE_URL"]
	}
	parsed, err := postgresURL(database)
	if err != nil {
		return settings{}, err
	}
	return settings{envPath: file, values: values, media: media, db: parsed}, nil
}

func readEnvironment(path string) (map[string]string, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("Usa un file di configurazione regolare e privato con permessi 0600.")
	}
	values, err := godotenv.Read(path)
	if err != nil {
		return nil, errors.New("Impossibile leggere il file di configurazione.")
	}
	return values, nil
}

func postgresURL(database string) (*url.URL, error) {
	return deploymentdb.Address(database, "shop-recovery")
}

func checkKeys(source, target map[string]string) error {
	for _, key := range []string{"APP_KEY", "APP_PREVIOUS_KEYS", "APP_CIPHER", "SHOP_APP_KEY"} {
		if strings.TrimSpace(source[key]) != strings.TrimSpace(target[key]) {
			return errors.New("La configurazione di recupero deve conservare le chiavi e la cifratura del backup.")
		}
	}
	return nil
}
