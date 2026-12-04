package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releaseagent"
	"app/internal/releasecontrol"
	"app/internal/releasefeed"
)

type testBundleTransport func(*http.Request) (*http.Response, error)

func (send testBundleTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

func TestSupervisorPersistsOneExactRequest(t *testing.T) {
	root := t.TempDir()
	digest := strings.Repeat("a", 64)
	active := releasecontrol.Release{Directory: "release", Version: "1.0.0", Channel: "stable", Sequence: 1,
		FeedSHA256: digest, ManifestSHA256: digest, BinarySHA256: digest}
	if err := releasecontrol.Save(root, releasecontrol.State{Format: 1, ConfigSHA256: digest, Active: active}); err != nil {
		t.Fatal(err)
	}
	supervisor := &updateSupervisor{root: root, channel: "stable", wake: make(chan struct{}, 1)}
	handler := supervisor.routes()
	post := func(proposal releaseagent.Proposal) int {
		t.Helper()
		body, err := json.Marshal(proposal)
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/requests", bytes.NewReader(body)))
		return response.Code
	}
	if code := post(releaseagent.Proposal{Version: active.Version, Sequence: 1, Digest: digest}); code != http.StatusConflict {
		t.Fatalf("accepted an already installed proposal: %d", code)
	}
	proposal := releaseagent.Proposal{Version: "1.1.0", Sequence: 2, Digest: strings.Repeat("b", 64)}
	if post(proposal) != http.StatusAccepted || post(proposal) != http.StatusAccepted || len(supervisor.wake) != 1 {
		t.Fatal("an identical retry should keep a single queued request")
	}
	if post(releaseagent.Proposal{Version: "1.2.0", Sequence: 3, Digest: strings.Repeat("c", 64)}) != http.StatusConflict {
		t.Fatal("accepted replacement of an already authorized proposal")
	}
	job, err := releaseagent.ReadJob(root)
	if err != nil || job == nil || job.Proposal != proposal || job.Phase != releaseagent.Queued {
		t.Fatalf("durable queue mismatch: %+v, %v", job, err)
	}
}

func TestDownloadUsesTheSignedSiblingAndChecksItsBytes(t *testing.T) {
	packageBytes := "exact approved archive bytes"
	var tampered bool
	transport := testBundleTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/stable/approved.tar.gz" {
			t.Errorf("unexpected download path %s", r.URL.Path)
		}
		result := packageBytes
		if tampered {
			result = strings.Repeat("x", len(packageBytes))
		}
		return &http.Response{StatusCode: http.StatusOK, ContentLength: int64(len(result)), Body: io.NopCloser(strings.NewReader(result))}, nil
	})
	feed, err := releasefeed.FeedURL("https://updates.example.test/stable/distribution.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(packageBytes))
	artifact := releasefeed.Artifact{Asset: "approved.tar.gz", Size: int64(len(packageBytes)), SHA256: hex.EncodeToString(sum[:])}
	file := filepath.Join(t.TempDir(), "bundle.tar.gz")
	if err := downloadBundle(t.Context(), feed, artifact, file, transport); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(file)
	if err != nil || string(content) != packageBytes {
		t.Fatalf("unexpected downloaded artifact: %v", err)
	}
	tampered = true
	if err := downloadBundle(t.Context(), feed, artifact, file+".tampered", transport); err == nil {
		t.Fatal("accepted a same-size modification to the signed archive")
	}
}
