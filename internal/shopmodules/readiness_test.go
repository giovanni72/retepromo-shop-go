package shopmodules

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releaseagent"
)

func TestReadinessPolicyFollowsAnInstallationAcrossUpgrades(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-readiness-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	lease, err := Init(root)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	entry := Entry{ID: Koala, Version: "1.0.0", Digest: strings.Repeat("a", 64), Enabled: true}
	if err := Save(root, []Entry{entry}); err != nil {
		t.Fatal(err)
	}
	required, err := LoadReadiness(root)
	if err != nil || !required.Required(entry) {
		t.Fatalf("legacy installation lost its default: %v", err)
	}

	running, err := Lock(root, false, false)
	if err != nil {
		t.Fatal(err)
	}
	change := releaseagent.ModuleReadinessChange{ID: entry.ID, Digest: entry.Digest, Installation: entry.InstallationID(), Required: new(false)}
	err = SetRequired(root, change)
	running.Close()
	if err != nil {
		t.Fatalf("setting policy while the web lease is held: %v", err)
	}
	policy, err := LoadReadiness(root)
	if err != nil || policy.Required(entry) {
		t.Fatalf("optional setting was not persisted: %v", err)
	}
	upgrade := entry
	upgrade.Installation = entry.InstallationID()
	upgrade.Version, upgrade.Digest = "1.1.0", strings.Repeat("b", 64)
	if err := Save(root, []Entry{upgrade}); err != nil {
		t.Fatal(err)
	}
	if policy.Required(upgrade) {
		t.Fatal("package update changed the readiness policy")
	}
	if err := SetRequired(root, change); !errors.Is(err, ErrReadinessConflict) {
		t.Fatalf("stale package version was accepted: %v", err)
	}

	reinstall := upgrade
	reinstall.Installation, err = NewInstallationID()
	if err != nil {
		t.Fatal(err)
	}
	if err := Save(root, []Entry{reinstall}); err != nil {
		t.Fatal(err)
	}
	if !policy.Required(reinstall) {
		t.Fatal("a new installation inherited a previous installation's optional policy")
	}
	change.Digest, change.Installation = reinstall.Digest, reinstall.InstallationID()
	if err := SetRequired(root, change); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, readinessFile), []byte(`{"koala-import":"garbage"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if policy, err := LoadReadiness(root); err == nil || !policy.Required(reinstall) {
		t.Fatalf("invalid policy relaxed readiness: %v", err)
	}
}

func TestAIReadinessIsOptionalUnlessExplicitlyRequired(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "ai-policy-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	lease, err := Init(root)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	entry := Entry{ID: Assistant, Version: "1.3.0", Digest: strings.Repeat("a", 64), Enabled: true}
	if err = Save(root, []Entry{entry}); err != nil {
		t.Fatal(err)
	}
	if Readiness(nil).Required(entry) {
		t.Fatal("AI blocked central readiness")
	}
	for _, required := range []bool{true, false} {
		if err = SetRequired(root, releaseagent.ModuleReadinessChange{ID: Assistant, Digest: entry.Digest, Installation: entry.InstallationID(), Required: &required}); err != nil {
			t.Fatal(err)
		}
		p, err := LoadReadiness(root)
		if err != nil || p.Required(entry) != required {
			t.Fatal(p, err)
		}
	}
}
