package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"app/internal/releaseagent"
	"app/internal/shopmodules"
)

func TestPublisherRevocationsOverrideDeploymentKeysAndPersist(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "publishers")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	serverKey, serverPEM := moduleTestPublicKey(t)
	serverFingerprint := shopmodules.Digest(serverKey)
	for _, name := range []string{"old.pem", "duplicate.pem"} {
		if err := os.WriteFile(filepath.Join(path, name), serverPEM, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := &updateSupervisor{root: root, env: filepath.Join(root, "shop.env"), units: managedServices{
		moduleRoot: filepath.Join(root, "modules"), managedModules: map[string]string{shopmodules.Koala: "koala.service"},
	}}
	writeConfig := func(editable bool) {
		t.Helper()
		value := fmt.Sprintf("APP_KEY=fixture\nCATALOG_MEDIA_ROOT=%s\nDATABASE_URL=postgres://fixture\nSHOP_MODULE_ROOT=%s\nSHOP_MODULE_PUBLISHERS_DIR=%s\nSHOP_MODULE_MANAGE_PUBLISHERS=%t\n",
			filepath.Join(root, "media"), s.units.moduleRoot, path, editable)
		if err := os.WriteFile(s.env, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	request := func(method string, input any) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		res := httptest.NewRecorder()
		s.routes().ServeHTTP(res, httptest.NewRequest(method, "/module-publishers", bytes.NewReader(body)))
		return res
	}
	revocation := releaseagent.PublisherFingerprint{Fingerprint: serverFingerprint}
	writeConfig(false)
	if status := request(http.MethodDelete, revocation).Code; status != http.StatusServiceUnavailable {
		t.Fatalf("revocation without enablement returned %d", status)
	}
	if !s.trustsPublisher(serverFingerprint) {
		t.Fatal("configured publisher is unavailable")
	}

	writeConfig(true)
	if status := request(http.MethodDelete, revocation).Code; status != http.StatusNoContent || s.trustsPublisher(serverFingerprint) {
		t.Fatalf("duplicate file keys were not excluded after revocation: %d", status)
	}
	if status := request(http.MethodDelete, revocation).Code; status != http.StatusNoContent {
		t.Fatalf("retry of the same revocation returned %d", status)
	}
	if _, err := os.Stat(filepath.Join(path, "old.pem")); err != nil {
		t.Fatal("server-provisioned key file was modified", err)
	}

	panelKey, panelPEM := moduleTestPublicKey(t)
	submission := releaseagent.PublisherKey{PublicKey: string(panelPEM)}
	if status := request(http.MethodPost, submission).Code; status != http.StatusNoContent {
		t.Fatalf("public key authorization returned %d", status)
	}
	writeConfig(false)
	restarted := &updateSupervisor{root: s.root, env: s.env, units: s.units}
	if !restarted.trustsPublisher(shopmodules.Digest(panelKey)) || restarted.trustsPublisher(serverFingerprint) {
		t.Fatal("publication decisions changed after restart")
	}
	status := httptest.NewRecorder()
	restarted.routes().ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/module-operations", nil))
	var snapshot releaseagent.ModuleStatus
	if err := json.Unmarshal(status.Body.Bytes(), &snapshot); err != nil || snapshot.Publishers == nil ||
		snapshot.Publishers.Editable || len(snapshot.Publishers.Fingerprints) != 1 {
		t.Fatalf("invalid publisher status: %s (%v)", status.Body.String(), err)
	}

	writeConfig(true)
	if status := request(http.MethodPost, releaseagent.PublisherKey{PublicKey: "-----BEGIN PRIVATE KEY-----"}).Code; status != http.StatusBadRequest {
		t.Fatalf("private key input returned %d", status)
	}
	if status := request(http.MethodPost, releaseagent.PublisherKey{PublicKey: string(serverPEM)}).Code; status != http.StatusNoContent ||
		!s.trustsPublisher(serverFingerprint) {
		t.Fatalf("reauthorization returned %d", status)
	}
}

func moduleTestPublicKey(t *testing.T) (ed25519.PublicKey, []byte) {
	t.Helper()
	key, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return key, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}
