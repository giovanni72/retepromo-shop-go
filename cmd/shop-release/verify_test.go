package main

import (
	"crypto/ed25519"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"app/internal/buildidentity"
	"app/internal/releasefeed"
)

func TestInspectAuthenticatesTheManifestAndEveryPayloadFile(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	info, files := fixtureRelease(t)
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	signature := ed25519.Sign(private, raw)
	archive := filepath.Join(t.TempDir(), "bundle.tar.gz")
	saveFixture(t, archive, raw, signature, files)
	verified, err := verifyArchive(archive, public, "")
	if err != nil || verified.Version != info.Version || !releasefeed.ValidDigest(verified.BinarySHA256) {
		t.Fatalf("verification result %+v, error %v", verified, err)
	}

	wrong, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyArchive(archive, wrong, ""); err == nil {
		t.Fatal("accepted the manifest with an unrelated key")
	}

	for i, file := range files {
		if file.Path == appFile {
			files[i] = literal(file.Path, []byte("x"))
			if err := identify(&files[i]); err != nil {
				t.Fatal(err)
			}
		}
	}
	saveFixture(t, archive, raw, signature, files)
	if _, err := verifyArchive(archive, public, ""); err == nil || !strings.Contains(err.Error(), appFile) {
		t.Fatalf("accepted a same-size binary replacement, error %v", err)
	}
}

func TestExtractedReleaseCannotContainUnlistedFilesOrChangedAssets(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	info, files := fixtureRelease(t)
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	files = append(files, literal(releaseFile, raw), literal(signatureFile, ed25519.Sign(private, raw)))
	for _, file := range files {
		content, err := file.open()
		if err != nil {
			t.Fatal(err)
		}
		write(t, directory, file.Path, content)
		content.Close()
	}
	if _, err := verifyDirectory(directory, public); err != nil {
		t.Fatal(err)
	}
	write(t, directory, ".env", strings.NewReader("APP_ENV=unexpected\n"))
	if _, err := verifyDirectory(directory, public); err == nil {
		t.Fatal("accepted an unsigned deployment configuration")
	}
	if err := os.Remove(filepath.Join(directory, ".env")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "public/build/assets/app.js"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := verifyDirectory(directory, public); err == nil {
		t.Fatal("accepted a modified staged asset")
	}
}

func fixtureRelease(t *testing.T) (manifest, []source) {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" || runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skip("unsupported package platform")
	}
	identity := buildidentity.Identity{Package: "app", OS: runtime.GOOS, Arch: runtime.GOARCH, Go: runtime.Version()}
	info := manifest{Format: 1, Product: product, Version: "1.2.3-preview.1", App: identity, Recovery: identity}
	info.Recovery.Package = "app/cmd/shop-recovery"
	var files []source
	for _, name := range required {
		data := "a"
		if name == clientFile {
			data = `{"resources/js/app.ts":{"file":"assets/app.js"},"resources/css/app.css":{"file":"assets/app.css"}}`
		}
		files = append(files, literal(name, []byte(data)))
	}
	files = append(files, literal("public/build/assets/app.js", []byte("a")), literal("public/build/assets/app.css", []byte("a")))
	slices.SortFunc(files, func(a, b source) int { return strings.Compare(a.Path, b.Path) })
	for i := range files {
		if err := identify(&files[i]); err != nil {
			t.Fatal(err)
		}
		info.Files = append(info.Files, files[i].fileEntry)
	}
	return info, files
}

func saveFixture(t *testing.T, path string, raw, signature []byte, files []source) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeArchive(file, raw, signature, files); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, dir, file string, r io.Reader) {
	t.Helper()
	if err := writeStaged(dir, file, r); err != nil {
		t.Fatal(err)
	}
}
