package feature_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Optional samples are generated only from synthetic HTTP fixtures.
func checkDocument(t *testing.T, name, body string) {
	t.Helper()
	if !strings.HasPrefix(body, "%PDF-") || !strings.HasSuffix(strings.TrimSpace(body), "%%EOF") {
		t.Fatal("incomplete PDF", name)
	}
	if dir := os.Getenv("SHOPDOC_SAMPLES"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, name+".pdf"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
