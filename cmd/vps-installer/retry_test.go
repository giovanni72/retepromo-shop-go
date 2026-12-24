package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReleaseRetryConsumesPayloadAndChecksActiveFeed(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"control", "bin"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range map[string]string{"control/activation.json": "{}", "bin/shop-release": `#!/bin/bash
echo '{"active":{"feed_sha256":"active"},"fenced":false,"previous":"old"}'
`} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, expected := range []string{"active", "old"} {
		payload := bytes.NewReader(make([]byte, 8<<20))
		c := exec.Command("bash", "-euo", "pipefail", "-c", "command -v flock >/dev/null || flock(){ :; }\nexpected="+expected+"\n"+releaseScript)
		c.Dir = dir
		c.Stdin = payload
		out, err := c.CombinedOutput()
		if (err == nil) != (expected == "active") || payload.Len() != 0 {
			t.Fatalf("%s: %v %s unread=%d", expected, err, out, payload.Len())
		}
	}
}
