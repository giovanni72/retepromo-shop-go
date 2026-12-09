package shopmodules

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/internal/koalaprotocol"
)

type testKoalaConnector struct {
	koalaprotocol.Connector
}

func (testKoalaConnector) BrandRows(_ context.Context, db koalaprotocol.Database, withLogos bool) ([]koalaprotocol.Brand, error) {
	if db.Password != "fixture-secret" || !withLogos {
		return nil, koalaprotocol.ErrLanguages
	}
	return []koalaprotocol.Brand{{ID: 1, Name: "Marchio", Logo: "brand/logo.png"}}, nil
}

func (testKoalaConnector) BrandColors(_ context.Context, db koalaprotocol.Database) ([]koalaprotocol.BrandColor, error) {
	if db.Password != "fixture-secret" {
		return nil, koalaprotocol.ErrColorLimit
	}
	return []koalaprotocol.BrandColor{{BrandID: 1, Name: "Navy", Code: "32", Hex: `["#1F2A44"]`}}, nil
}

func (testKoalaConnector) Download(_ context.Context, _ koalaprotocol.FileServer, name string) ([]byte, error) {
	if name == "absent.png" {
		return nil, koalaprotocol.ErrFTPFileMissing
	}
	return []byte{0, 248, 20}, nil
}

func TestKoalaModuleRequiresTokenAndMatchingVersion(t *testing.T) {
	descriptor := Descriptor{ID: Koala, Version: "1.0.0", Protocol: Protocol, Capability: CatalogSource}
	handler := koalaHandler(strings.Repeat("a", 64), descriptor, testKoalaConnector{})
	payload := `{"database":{"password":"fixture-secret"},"with_images":true}`
	for _, test := range []struct {
		token   string
		version string
		status  int
	}{
		{token: "wrong", version: descriptor.Version, status: http.StatusUnauthorized},
		{token: strings.Repeat("a", 64), version: "2.0.0", status: http.StatusConflict},
		{token: strings.Repeat("a", 64), version: descriptor.Version, status: http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodPost, "/brands", strings.NewReader(payload))
		request.Header.Set("Authorization", "Bearer "+test.token)
		request.Header.Set(scopeHeader, test.version)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != test.status || strings.Contains(response.Body.String(), "fixture-secret") {
			t.Fatalf("unexpected status or leaked credentials: %d", response.Code)
		}
	}
}

func TestKoalaClientPreservesLogosAndFTPOutcomes(t *testing.T) {
	root, err := os.MkdirTemp("/tmp", "rp-koala-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	token := strings.Repeat("a", 64)
	if err := os.WriteFile(filepath.Join(root, Koala+".token"), []byte(token), 0o600); err != nil {
		t.Fatal(err)
	}
	module, err := NewKoalaClient(root, Entry{ID: Koala, Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	end := make(chan error, 1)
	go func() { end <- ServeKoala(ctx, Socket(root, Koala), token, module.descriptor, testKoalaConnector{}) }()
	t.Cleanup(func() {
		cancel()
		if err := <-end; err != nil {
			t.Error(err)
		}
	})
	start := time.NewTimer(3 * time.Second)
	defer start.Stop()
	for module.Ready(ctx) != nil {
		select {
		case <-start.C:
			t.Fatal("Koala socket did not become ready")
		case <-time.After(10 * time.Millisecond):
		}
	}
	rows, err := module.BrandRows(ctx, koalaprotocol.Database{Password: "fixture-secret"}, true)
	if err != nil || len(rows) != 1 || rows[0].Logo != "brand/logo.png" {
		t.Fatalf("unexpected Koala brands: %+v %v", rows, err)
	}
	if _, err := module.BrandRows(ctx, koalaprotocol.Database{}, false); !errors.Is(err, koalaprotocol.ErrLanguages) {
		t.Fatalf("unexpected language error: %v", err)
	}
	colors, err := module.BrandColors(ctx, koalaprotocol.Database{Password: "fixture-secret"})
	if err != nil || len(colors) != 1 || colors[0] != (koalaprotocol.BrandColor{BrandID: 1, Name: "Navy", Code: "32", Hex: `["#1F2A44"]`}) {
		t.Fatalf("unexpected Koala colours: %+v %v", colors, err)
	}
	if _, err := module.BrandColors(ctx, koalaprotocol.Database{}); !errors.Is(err, koalaprotocol.ErrColorLimit) {
		t.Fatalf("unexpected colour limit error: %v", err)
	}
	content, err := module.Download(ctx, koalaprotocol.FileServer{}, "logo.png")
	if err != nil || !bytes.Equal(content, []byte{0, 248, 20}) {
		t.Fatalf("unexpected Koala image: %v %v", content, err)
	}
	if _, err := module.Download(ctx, koalaprotocol.FileServer{}, "absent.png"); !errors.Is(err, koalaprotocol.ErrFTPFileMissing) {
		t.Fatalf("unexpected missing file error: %v", err)
	}
}

func TestKoalaClientRejectsTruncatedAndExcessRows(t *testing.T) {
	for _, raw := range []string{`[{"id":1}`, `[{"id":1},{"id":2}]`, `[{"id":1}]{}`} {
		client := &KoalaClient{client: &http.Client{Transport: testKoalaResponse(raw)}}
		if _, err := koalaRows[koalaprotocol.Brand](t.Context(), client, "/brands", koalaCatalogRequest{}, 1); !errors.Is(err, koalaprotocol.ErrUnavailable) {
			t.Fatalf("malformed response was accepted: %s", raw)
		}
	}
}

type testKoalaResponse string

func (r testKoalaResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(r)))}, nil
}

type testKoalaStatus int

func (s testKoalaStatus) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(s), Body: io.NopCloser(strings.NewReader(""))}, nil
}

func TestKoalaClientReadsNoColoursFromAnOlderModule(t *testing.T) {
	older := &KoalaClient{client: &http.Client{Transport: testKoalaStatus(http.StatusNotFound)}}
	colors, err := older.BrandColors(t.Context(), koalaprotocol.Database{})
	if err != nil || colors == nil || len(colors) != 0 {
		t.Fatalf("an older module must yield no colours: %v %v", colors, err)
	}
	if _, err := older.BrandRows(t.Context(), koalaprotocol.Database{}, false); !errors.Is(err, koalaprotocol.ErrUnavailable) {
		t.Fatalf("a missing brand route must stay unavailable: %v", err)
	}
	broken := &KoalaClient{client: &http.Client{Transport: testKoalaStatus(http.StatusBadGateway)}}
	if _, err := broken.BrandColors(t.Context(), koalaprotocol.Database{}); !errors.Is(err, koalaprotocol.ErrUnavailable) {
		t.Fatalf("a failing module must stay unavailable: %v", err)
	}
}
