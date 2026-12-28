package shops

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"app/internal/releasecontrol"
)

func TestNodeFiles(t *testing.T) {
	home := t.TempDir()
	n := Network{backupHome: home, moduleRoot: filepath.Join(home, "modules"), root: filepath.Join(home, "shops")}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	for _, d := range []string{"modules", "control/releases/current", "vault"} {
		check(os.MkdirAll(filepath.Join(home, d), 0700))
	}
	for _, f := range []string{"store.env", "shops.env", "vault/password", "control/releases/current/program", "modules/registry.json"} {
		check(os.WriteFile(filepath.Join(home, f), []byte("[]"), 0600))
	}
	digest := strings.Repeat("a", 64)
	check(releasecontrol.Save(filepath.Join(home, "control"), releasecontrol.State{Format: 1, ConfigSHA256: digest, Active: releasecontrol.Release{Directory: "current", Version: "1.0.0", Channel: "stable", ManifestSHA256: digest, BinarySHA256: digest, FeedSHA256: digest, Sequence: 1}}))
	var b bytes.Buffer
	check(n.nodeFiles(t.Context(), &b))
	r := tar.NewReader(&b)
	found := false
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		check(e)
		if h.Name == "vault/password" {
			t.Fatal("credenziali deposito")
		}
		if h.Name == "control/releases/current/program" {
			found = true
		}
	}
	if !found {
		t.Fatal("release assente")
	}
}
