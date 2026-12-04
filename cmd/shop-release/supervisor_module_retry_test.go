package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/shopmodules"
)

func TestRetryPinsTheAuthorizedPackageAndRejectsStaleAttempts(t *testing.T) {
	root := t.TempDir()
	moduleRoot := shortModuleRoot(t)
	lease, err := shopmodules.Init(moduleRoot)
	if err != nil {
		t.Fatal(err)
	}
	lease.Close()
	key, publicPEM := moduleTestPublicKey(t)
	publishers := filepath.Join(root, "publishers")
	if err := os.Mkdir(publishers, 0o700); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(publishers, "fixture.pem")
	if err := os.WriteFile(keyPath, publicPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(root, "shop.env")
	config := fmt.Sprintf("APP_KEY=fixture\nCATALOG_MEDIA_ROOT=%s\nDATABASE_URL=postgres://fixture\nSHOP_MODULE_ROOT=%s\nSHOP_MODULE_PUBLISHERS_DIR=%s\n",
		filepath.Join(root, "media"), moduleRoot, publishers)
	if err := os.WriteFile(env, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := strings.Repeat("a", 64)
	if err := releasecontrol.Save(root, releasecontrol.State{Format: 1, ConfigSHA256: digest, Active: releasecontrol.Release{
		Directory: "release", Version: "1.0.0", Channel: "stable", Sequence: 1,
		FeedSHA256: digest, ManifestSHA256: digest, BinarySHA256: digest,
	}}); err != nil {
		t.Fatal(err)
	}
	before := shopmodules.Entry{ID: shopmodules.Koala, Version: "1.0.0", Digest: digest}
	if err := shopmodules.Save(moduleRoot, []shopmodules.Entry{before}); err != nil {
		t.Fatal(err)
	}

	s := &updateSupervisor{root: root, env: env, channel: "stable", wake: make(chan struct{}, 1),
		units: managedServices{moduleRoot: moduleRoot, managedModules: map[string]string{before.ID: "koala.service"}}}
	proposal := releaseagent.ModuleProposal{ID: before.ID, Action: releaseagent.ModuleUpdate, Digest: strings.Repeat("b", 64)}
	preview := releaseagent.PackagePreview{Token: strings.Repeat("c", 64), Proposal: proposal, Version: "1.1.0",
		CurrentVersion: "1.0.0", Platform: "linux/arm64", Signer: shopmodules.Digest(key)}
	archive := filepath.Join(root, modulePreviewBundle)
	if err := os.WriteFile(archive, []byte("approved package fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.pinModuleArchive(preview); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(archive); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive, []byte("new unapproved preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	job := moduleJournal{ModuleJob: releaseagent.ModuleJob{Proposal: proposal, Phase: releaseagent.Failed},
		Attempt: strings.Repeat("d", 64), Before: &before, Package: &preview, Pinned: true}
	if err := s.writeModuleJournal(job); err != nil {
		t.Fatal(err)
	}

	handler := s.routes()
	retry := func(attempt string) int {
		t.Helper()
		raw, err := json.Marshal(releaseagent.ModuleRetry{Attempt: attempt})
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/module-operations/retry", bytes.NewReader(raw)))
		return response.Code
	}
	status := func() releaseagent.ModuleStatus {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/module-operations", nil))
		var view releaseagent.ModuleStatus
		if err := json.Unmarshal(response.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	if view := status(); view.Retry == nil || view.Retry.Attempt != job.Attempt {
		t.Fatalf("failed job not retryable: %+v", view)
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if status().Retry != nil || retry(job.Attempt) != http.StatusConflict {
		t.Fatal("package with a revoked signer was offered or accepted")
	}
	if err := os.WriteFile(keyPath, publicPEM, 0o644); err != nil {
		t.Fatal(err)
	}

	if retry(strings.Repeat("e", 64)) != http.StatusConflict {
		t.Fatal("accepted a different attempt")
	}
	if retry(job.Attempt) != http.StatusAccepted || retry(job.Attempt) != http.StatusAccepted || len(s.wake) != 1 {
		t.Fatal("retry was not queued exactly once")
	}
	queued, err := readModuleJournal(root)
	if err != nil || queued.Phase != releaseagent.Queued || queued.RetryOf != job.Attempt || queued.Attempt == job.Attempt ||
		*queued.Package != preview || !queued.Pinned {
		t.Fatalf("retry was not durably bound to the approved package: %+v, %v", queued, err)
	}
	file, err := s.openApprovedPackage(*queued)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(file)
	file.Close()
	if err != nil || string(raw) != "approved package fixture" {
		t.Fatalf("retry used the wrong package: %q, %v", raw, err)
	}

	if err := s.recordModule(*queued, releaseagent.Recovery); err != nil {
		t.Fatal(err)
	}
	if status().Retry != nil || retry(queued.Attempt) != http.StatusConflict {
		t.Fatal("recovery operation was retried without reconciliation")
	}
	if err := s.recordModule(*queued, releaseagent.Succeeded); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.approvedModulePath(preview.Token)); !os.IsNotExist(err) {
		t.Fatalf("completed operation did not release its archive: %v", err)
	}
}
