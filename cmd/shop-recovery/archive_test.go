package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVerifyRequiresTheExactPrivateSnapshot(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	store := filepath.Join(root, "media", "example")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(store, "original")
	for name, content := range map[string]string{
		original:                               "image fixture",
		filepath.Join(root, databaseFile):      "PGDMP test header only",
		filepath.Join(root, configurationFile): "APP_ENV=testing\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := index(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	header, err := json.Marshal(manifest{Format: 1, Created: time.Now(), Postgres: 17, Migrations: 1,
		MigrationSHA: entries[databaseFile].SHA256, Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, manifestFile), header, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyArchive(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(original, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyArchive(t.Context(), root); err == nil {
		t.Fatal("accepted an image with public permissions")
	}
	if err := os.Chmod(original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(original, []byte("forged image!"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyArchive(t.Context(), root); err == nil {
		t.Fatal("accepted a same-size modification to a tracked image")
	}
}

func TestRecoveryURLRejectsOptionsThatCanSelectAnotherDatabase(t *testing.T) {
	for _, query := range []string{"host=elsewhere", "dbname=production", "sslmode=require&sslmode=disable"} {
		if _, err := postgresURL("postgres://test@localhost/recovery?" + query); err == nil {
			t.Errorf("accepted %q", query)
		}
	}
	address, err := postgresURL("postgres://test:with%3Aseparator@[::1]/recovery?sslmode=verify-full")
	if err != nil || address.Port() != "5432" || address.Hostname() != "::1" {
		t.Fatalf("expected the explicit recovery address, got error %v", err)
	}
}
