package main

import (
	"app/internal/storagebox"
	"os"
	"path/filepath"
	"testing"
)

func TestDeploymentMissingManagedVault(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "vault"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "vault", "managed"), []byte("active"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := (deploymentEnv{}).repository(filepath.Join(home, "control")); err == nil {
		t.Fatal("local fallback after settings loss")
	}
}

func TestDeploymentResticScratch(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "vault")
	if err := os.Mkdir(settings, 0700); err != nil {
		t.Fatal(err)
	}
	pass := filepath.Join(settings, "password")
	if err := os.WriteFile(pass, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	data := "SHOPS_RESTIC_REPOSITORY=sftp:lab:data\nSHOPS_RESTIC_PASSWORD_FILE=" + pass + "\nSHOPS_BACKUP_NODE=node1\nSHOPS_RESTIC_TMPDIR=/missing/mount\n"
	if err := os.WriteFile(filepath.Join(settings, "settings"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHOPS_RESTIC_TMPDIR", "/other")
	v, err := (deploymentEnv{}).repository(filepath.Join(dir, "control"))
	if err != nil || v.Scratch != "/missing/mount" || v.Command(t.Context(), "backup").Err == nil {
		t.Fatal("profilo di backup ignorato", err)
	}
}

func TestRemoteDeployment(t *testing.T) {
	if os.Getenv("RP_LAB_DSN") == "" {
		t.Skip("scripts/test-box-postgres.sh")
	}
	s := deploymentEnv{raw: []byte("fixture"), values: map[string]string{"DATABASE_URL": os.Getenv("RP_LAB_DSN"), "CATALOG_MEDIA_ROOT": t.TempDir(), "SHOPS_RESTIC_REPOSITORY": os.Getenv("RESTIC_REPOSITORY"), "SHOPS_RESTIC_PASSWORD_FILE": os.Getenv("RESTIC_PASSWORD_FILE"), "SHOPS_BACKUP_NODE": "node1"}}
	v, e := s.repository(t.TempDir() + "/control")
	if e != nil {
		t.Fatal(e)
	}
	if id, e := s.saveRemote(t.Context(), v); e != nil || !storagebox.ID.MatchString(id) {
		t.Fatal(id, e)
	}
	s.values["SHOPS_RESTIC_PASSWORD_FILE"] = "/missing"
	if _, e = s.repository(t.TempDir() + "/control"); e == nil {
		t.Fatal("fallback locale")
	}
}
