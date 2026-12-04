package releasefeed

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerifyBindsTheFeedChannelAndSequence(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	distribution := Distribution{Format: 1, Product: Product, Channel: Stable, Revision: strings.Repeat("a", 40), Sequence: 9, Version: "4.2.0",
		Artifacts: []Artifact{{Platform: "linux/arm64", Asset: "app.tar.gz", Size: 1, SHA256: strings.Repeat("b", 64),
			ManifestSHA256: strings.Repeat("c", 64), BinarySHA256: strings.Repeat("d", 64)}}}
	raw, err := Sign(distribution, private)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(raw, Stable, public)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(raw, Preview, public); !errors.Is(err, ErrFormat) {
		t.Fatalf("accepted stable feed in preview: %v", err)
	}
	if err := verified.Advance(9, verified.Digest); err != nil {
		t.Fatal(err)
	}
	if err := verified.Advance(9, strings.Repeat("f", 64)); !errors.Is(err, ErrReplay) {
		t.Fatalf("accepted same sequence and different payload: %v", err)
	}
	if err := verified.Advance(10, verified.Digest); !errors.Is(err, ErrReplay) {
		t.Fatalf("accepted an older sequence: %v", err)
	}
	distribution.Dirty = true
	if _, err := Sign(distribution, private); !errors.Is(err, ErrFormat) {
		t.Fatalf("signed a dirty build on stable: %v", err)
	}
}

func TestFetchRejectsRedirectsAndEnforcesSize(t *testing.T) {
	requests := make(chan string, 8)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Path
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/valid", http.StatusFound)
		case "/huge":
			_, _ = w.Write([]byte(strings.Repeat("x", MaxDocument+1)))
		default:
			_, _ = w.Write([]byte(`{"test":"ok"}`))
		}
	}))
	defer server.Close()
	for path, expected := range map[string]error{"/redirect": ErrUnavailable, "/huge": ErrFormat, "/valid": nil} {
		address, err := FeedURL(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Fetch(t.Context(), address, server.Client().Transport)
		if !errors.Is(err, expected) || <-requests != path {
			t.Fatalf("check of %s: %v", path, err)
		}
	}
	if len(requests) != 0 {
		t.Fatal("followed a feed redirect")
	}
}

func TestVersionOrderUsesSemVerPrecedence(t *testing.T) {
	versions := []string{"2.1.0-preview.2", "2.1.0-preview.10", "2.1.0", "2.10.0", "3.0.0"}
	for i, version := range versions {
		if !ValidVersion(version) || (i > 0 && CompareVersion(versions[i-1], version) != -1) {
			t.Fatalf("unexpected ordering around %s", version)
		}
	}
	if ValidVersion("2.1.0-preview.01") || CompareVersion("2.1.0+buildA", "2.1.0+buildB") != 0 {
		t.Fatal("accepted leading zero in numeric prerelease or compared build metadata")
	}
}
