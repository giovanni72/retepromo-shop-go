package feature_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/factory"
	"go.laravel.com/laraveltest"

	"app/database/factories"
	"app/internal/releasefeed"
	"app/models"
	"app/services"
	"app/tests"
)

type updateFeedTransport func(*http.Request) (*http.Response, error)

func (send updateFeedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return send(request)
}

func TestAdminReleaseFeedRetainsTheLastTrustedSequence(t *testing.T) {
	public, signer, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "feed.pub")
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded}), 0o600); err != nil {
		t.Fatal(err)
	}
	const feedURL = "https://updates.example.test/releases/distribution.json"
	const page = "/admin/updates"
	const check = page + "/checks"
	const install = page + "/requests"
	const table = "application_release_feed_checks"
	client := tests.NewAdmin(t, laraveltest.Env(map[string]string{
		"RELEASE_FEED_URL": feedURL, "RELEASE_PUBLIC_KEY": keyPath, "RELEASE_CHANNEL": "preview",
	}))
	owner := client.Create(factories.User.State(factories.Admin))
	admin := client.ActingAs(&owner)
	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Supporto aggiornamenti", "permissions": []string{"operations.read"}}).
		AssertRedirect("/admin/settings/roles")
	role := catalogID(t, admin, "admin_roles", "name", "Supporto aggiornamenti")
	delegate := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID = true, true, &role
	}))
	body := []byte(nil)
	status := http.StatusOK
	requests := 0
	services.From(client.Context()).Updates.Transport = updateFeedTransport(func(request *http.Request) (*http.Response, error) {
		requests++
		if request.URL.String() != feedURL || request.Method != http.MethodGet {
			t.Errorf("unexpected feed request: %s %s", request.Method, request.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header)}, nil
	})
	client.NewBrowser().Get(page).AssertRedirect("/admin/login")
	client.NewBrowser().ActingAs(&delegate).Get(page).AssertForbidden()
	client.NewBrowser().ActingAs(&delegate).Post(check, nil).AssertForbidden()
	client.NewBrowser().ActingAs(&delegate).PostJSON(install, map[string]any{}).AssertForbidden()
	admin.PostJSON(install, map[string]any{"version": "invalid"}).AssertUnprocessable()
	admin.Get(page).AssertHeader("Cache-Control", "no-store").AssertInertia("Admin/Updates").
		AssertProp("admin.owner", true).AssertProp("update.state", "unchecked")
	if requests != 0 {
		t.Fatalf("read-only or unauthorized requests checked the feed %d times", requests)
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH
	if platform != "darwin/arm64" && platform != "darwin/amd64" && platform != "linux/arm64" && platform != "linux/amd64" {
		t.Skip("unsupported package platform")
	}
	distribution := releasefeed.Distribution{Format: 1, Product: releasefeed.Product, Channel: releasefeed.Preview, Sequence: 5, Version: "1.1.0-preview.1",
		Artifacts: []releasefeed.Artifact{{Platform: platform, Asset: "preview.tar.gz", Size: 128, SHA256: strings.Repeat("a", 64),
			ManifestSHA256: strings.Repeat("b", 64), BinarySHA256: strings.Repeat("c", 64)}}}
	sign := func() []byte {
		t.Helper()
		body, err := releasefeed.Sign(distribution, signer)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	body = sign()
	admin.Post(check, nil).AssertRedirect(page)
	admin.Get(page).AssertInertia("Admin/Updates").AssertProp("update.state", "available").AssertProp("update.catalog_version", "1.1.0-preview.1")
	admin.PostJSON(install, map[string]any{"version": distribution.Version, "sequence": 5, "digest": strings.Repeat("d", 64)}).AssertRedirect(page)
	distribution.Sequence, distribution.Version = 4, "1.0.0"
	body = sign()
	admin.Post(check, nil).AssertRedirect(page)
	distribution.Sequence = 5
	body = sign()
	admin.Post(check, nil).AssertRedirect(page)
	body = bytes.Replace(body, []byte("1.0.0"), []byte("2.0.0"), 1)
	admin.Post(check, nil).AssertRedirect(page)
	status = http.StatusBadGateway
	admin.Post(check, nil).AssertRedirect(page)
	admin.Get(page).AssertInertia("Admin/Updates").AssertProp("update.catalog_version", "1.1.0-preview.1").AssertProp("update.sequence", 5)
	admin.AssertDatabaseCount(table, 1)
	admin.AssertDatabaseHas(table, db.Values{"sequence": 5})

	status = http.StatusOK
	distribution.Sequence, distribution.Version = 6, "1.2.0-preview.1"
	distribution.Artifacts[0].Platform = "linux/amd64"
	if platform == "linux/amd64" {
		distribution.Artifacts[0].Platform = "linux/arm64"
	}
	body = sign()
	admin.Post(check, nil).AssertRedirect(page)
	admin.Get(page).AssertInertia("Admin/Updates").AssertProp("update.state", "unsupported").AssertProp("update.sequence", 6)
}
