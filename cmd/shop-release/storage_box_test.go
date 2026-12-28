package main

import (
	"app/internal/storagebox"
	"os"
	"testing"
)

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
