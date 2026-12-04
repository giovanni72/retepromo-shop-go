package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
)

func TestApplicationJobPreventsSupervisorChange(t *testing.T) {
	root := t.TempDir()
	digest := strings.Repeat("a", 64)
	active := releasecontrol.Release{Directory: "release", Version: "1.0.0", Channel: "stable", Sequence: 1,
		FeedSHA256: digest, ManifestSHA256: digest, BinarySHA256: digest}
	if err := releasecontrol.Save(root, releasecontrol.State{Format: 1, ConfigSHA256: digest, Active: active}); err != nil {
		t.Fatal(err)
	}
	config := launchConfig{ControlRoot: root, Channel: "stable"}
	if err := applicationIdle(config); err != nil {
		t.Fatal(err)
	}
	saveJob := func(phase string) {
		t.Helper()
		job := releaseagent.Job{Proposal: releaseagent.Proposal{Version: "1.1.0", Sequence: 2, Digest: digest}, Phase: phase}
		raw, err := json.Marshal(job)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, releaseagent.JobFile), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, phase := range []string{releaseagent.Queued, releaseagent.Activating, releaseagent.Recovery} {
		saveJob(phase)
		if err := applicationIdle(config); err == nil {
			t.Fatalf("allowed a supervisor change during %s", phase)
		}
	}
	saveJob(releaseagent.Succeeded)
	if err := applicationIdle(config); err != nil {
		t.Fatal(err)
	}
}

func TestRollbackDoesNotResetSupervisorVersionWatermark(t *testing.T) {
	old := engineRecord{Version: "1.0.0", Arch: "arm64", Digest: strings.Repeat("a", 64)}
	highest := engineRecord{Version: "1.1.0", Arch: "arm64", Digest: strings.Repeat("b", 64)}
	state := engineState{Active: old, Highest: highest}
	if err := refuseOld(state, old); err == nil {
		t.Fatal("accepted the old version via a new install after a rollback")
	}
	altered := highest
	altered.Digest = strings.Repeat("c", 64)
	if err := refuseOld(state, altered); err == nil {
		t.Fatal("accepted different bytes under the same signed version")
	}
	if err := refuseOld(state, highest); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRecordRejectsWritableVersionsDirectory(t *testing.T) {
	root := t.TempDir()
	record := engineRecord{Version: "1.0.0", Arch: "arm64", Digest: strings.Repeat("a", 64)}
	directory := engineDirectory(root, record)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(directory), 0o775); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyRecord(root, record, nil); err == nil || !strings.Contains(err.Error(), "directory delle versioni") {
		t.Fatalf("expected rejection before reading the installed engine, got %v", err)
	}
}
