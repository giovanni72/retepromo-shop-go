package media

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSharedArchive(t *testing.T) {
	a := SharedArchive{t.TempDir()}
	src := t.TempDir()
	f := File{StorageKey: "first", Width: 650, Height: 20}
	if err := os.Mkdir(filepath.Join(src, "first"), 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(src, f.Original()))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(file, image.NewRGBA(image.Rect(0, 0, 650, 20))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	url, err := a.Publish(t.Context(), src, f)
	if err != nil {
		t.Fatal(err)
	}
	hash := SharedHash(url)
	first, _ := os.Stat(filepath.Join(src, f.Original()))
	linked, err := os.Stat(filepath.Join(a.bundle(hash), "original"))
	if err != nil || !os.SameFile(first, linked) {
		t.Fatal("original copied", err)
	}
	if err = os.Rename(filepath.Join(src, "first"), filepath.Join(src, "other")); err != nil {
		t.Fatal(err)
	}
	f.StorageKey = "other"
	if again, e := a.Publish(t.Context(), src, f); e != nil || again != url {
		t.Fatal(again, e)
	}
	if err = os.Remove(filepath.Join(src, f.Original())); err != nil {
		t.Fatal(err)
	}
	for _, profile := range []string{"original", "thumbnail", "small", "card", "detail", "large"} {
		w := httptest.NewRecorder()
		a.Serve(w, httptest.NewRequest("GET", SharedPrefix+hash+"/"+profile, nil), func(h string) bool { return h == hash })
		if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
			t.Fatal(profile, w.Code)
		}
		info, e := png.DecodeConfig(w.Body)
		if e != nil || profile == "card" && info.Width != 512 {
			t.Fatal(profile, info, e)
		}
	}
	for _, path := range []string{url, SharedPrefix + "../original", url + "/../other"} {
		w := httptest.NewRecorder()
		a.Serve(w, httptest.NewRequest("GET", path, nil), func(string) bool { return path != url })
		if w.Code != 404 {
			t.Fatal(path)
		}
	}
}

func TestConcurrentPublication(t *testing.T) {
	a := SharedArchive{t.TempDir()}
	src := t.TempDir()
	f := File{StorageKey: "same", Width: 20, Height: 20}
	if err := os.Mkdir(filepath.Join(src, "same"), 0700); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(filepath.Join(src, f.Original()))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(file, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	file.Close()
	results := make(chan string, 8)
	for range 8 {
		go func() {
			url, e := a.Publish(t.Context(), src, f)
			if e != nil {
				t.Error(e)
			}
			results <- url
		}()
	}
	first := <-results
	for range 7 {
		if next := <-results; next != first || SharedHash(next) == "" {
			t.Error(next)
		}
	}
	entries, err := filepath.Glob(filepath.Join(a.Root, "v1", "*", "*"))
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestNodeReceivesSharedOriginal(t *testing.T) {
	a := SharedArchive{Root: t.TempDir()}
	var body bytes.Buffer
	if err := png.Encode(&body, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(body.Bytes()))
	if a.Receive(t.Context(), hash, []byte("corrupt")) == nil || a.HasOriginal(hash) {
		t.Fatal("corrupt")
	}
	for range 2 {
		if err := a.Receive(t.Context(), hash, body.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if !a.HasOriginal(hash) {
		t.Fatal("missing")
	}
	if _, err := os.Stat(filepath.Join(a.bundle(hash), "thumbnail")); err != nil {
		t.Fatal(err)
	}
}
