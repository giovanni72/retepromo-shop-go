package shops

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestRemoteReference(t *testing.T) {
	n := Network{key: "node"}
	ref := n.remoteReference("shop_"+strings.Repeat("a", 24), "full", strings.Repeat("b", 64))
	if _, _, _, e := n.parseRemote(ref); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{strings.Replace(ref, "full", "database", 1), ref + "x", strings.Replace(ref, "shop_a", "shop_b", 1)} {
		if _, _, _, e := n.parseRemote(name); e == nil {
			t.Fatal(name)
		}
	}
}
func TestMigrationRemote(t *testing.T) {
	if os.Getenv("RP_LAB_DSN") == "" {
		t.Skip("scripts/test-box-postgres.sh")
	}
	dir := t.TempDir()
	n := Network{root: dir, repository: vault{URL: os.Getenv("RESTIC_REPOSITORY"), PasswordFile: os.Getenv("RESTIC_PASSWORD_FILE"), Node: "node1"}}
	id := "shop_" + strings.Repeat("c", 24)
	ctx := context.WithValue(t.Context(), upgradeDestination{}, n.repository)
	name, e := MigrationBackup(ctx, id, os.Getenv("RP_LAB_DSN"), dir)
	if e != nil || !strings.HasPrefix(name, "restic:") {
		t.Fatal(name, e)
	}
	if files, e := os.ReadDir(dir); e != nil || len(files) != 0 {
		t.Fatal("copia locale")
	}
	if e = n.eraseRemote(ctx, id); e != nil {
		t.Fatal(e)
	}
	if e = n.eraseRemote(ctx, id); e != nil {
		t.Fatal(e)
	}
}
