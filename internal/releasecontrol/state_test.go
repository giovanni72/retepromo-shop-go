//go:build darwin || linux

package releasecontrol

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releaseagent"
)

func TestActivationRequiresAnExclusiveLease(t *testing.T) {
	root := t.TempDir()
	initial, err := Acquire(root, true, true)
	if err != nil {
		t.Fatal(err)
	}
	initial.Close()
	web, err := Acquire(root, false, false)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := Acquire(root, false, false)
	if err != nil {
		web.Close()
		t.Fatal(err)
	}
	if locked, err := Acquire(root, true, false); err == nil {
		locked.Close()
		t.Error("an activation acquired the lease with the application running")
	}
	web.Close()
	worker.Close()
	update, err := Acquire(root, true, false)
	if err != nil {
		t.Fatal(err)
	}
	defer update.Close()
	if locked, err := Acquire(root, false, false); err == nil {
		locked.Close()
		t.Fatal("an app process acquired its lease during activation")
	}
}

func TestPersistentFenceBlocksRuntimeAfterDeploymentLeaseCloses(t *testing.T) {
	root := t.TempDir()
	lease, err := Acquire(root, true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	digest := strings.Repeat("a", 64)
	active := Release{Directory: "active", Version: "1.0.0", ManifestSHA256: digest, BinarySHA256: digest,
		Channel: "stable", FeedSHA256: digest, Sequence: 1}
	if err := Save(root, State{Format: 1, ConfigSHA256: digest, Active: active}); err != nil {
		t.Fatal(err)
	}
	if err := Fence(root); err != nil {
		t.Fatal(err)
	}
	lease.Close()
	if lock, err := Protect(root, "", []string{"serve"}, digest); err == nil || !strings.Contains(err.Error(), "avvio sospeso") {
		if lock != nil {
			lock.Close()
		}
		t.Fatalf("expected the persistent fence to block startup, got %v", err)
	}
}

func TestSupervisorRestartDoesNotStartUnverifiedServices(t *testing.T) {
	root := t.TempDir()
	job := releaseagent.Job{Proposal: releaseagent.Proposal{Version: "1.1.0", Sequence: 2, Digest: strings.Repeat("a", 64)}, Phase: releaseagent.Starting}
	data, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, releaseagent.JobFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err := AcquireSupervisor(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSupervisor(root); err != nil {
		lock.Close()
		t.Fatal(err)
	}
	lock.Close()
	if err := checkSupervisor(root); err == nil {
		t.Fatal("a service started without the supervising process during the restart window")
	}
}

func TestFirstInstallationGuardRequiresACommitOrLiveInstaller(t *testing.T) {
	root := t.TempDir()
	if err := CheckInstallation(root, false); err != nil {
		t.Fatal(err)
	}
	if err := CheckInstallation(root, true); err == nil {
		t.Fatal("explicit guard accepted a missing installation journal")
	}
	lease, err := AcquireInstallation(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	digest := strings.Repeat("a", 64)
	target := Release{Directory: "active", Version: "1.0.0", ManifestSHA256: digest, BinarySHA256: digest,
		Channel: "stable", FeedSHA256: digest, Sequence: 1}
	install := Installation{Phase: InstallPreparing, Target: target, ConfigSHA256: digest}
	if err := SaveInstallation(root, install); err != nil {
		t.Fatal(err)
	}
	if err := CheckInstallation(root, true); err == nil {
		t.Fatal("services were allowed to start during initial migrations")
	}
	install.Phase = InstallChecking
	if err := SaveInstallation(root, install); err != nil {
		t.Fatal(err)
	}
	if err := CheckInstallation(root, true); err != nil {
		t.Fatal(err)
	}
	if InstallationComplete(root) {
		t.Fatal("updates were allowed before the first installation completed")
	}
	lease.Close()
	if err := CheckInstallation(root, true); err == nil {
		t.Fatal("services were allowed to run after an interrupted installation")
	}
	install.Phase = InstallComplete
	if err := SaveInstallation(root, install); err != nil {
		t.Fatal(err)
	}
	if err := CheckInstallation(root, true); err != nil || !InstallationComplete(root) {
		t.Fatalf("committed installation did not allow startup and updates: %v", err)
	}
}
