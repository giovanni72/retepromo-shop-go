package main

import (
	"crypto/ed25519"
	"golang.org/x/crypto/ssh"
	"strings"
	"testing"
)

func TestStorageBoxProfile(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(nil)
	k, _ := ssh.NewPublicKey(pub)
	suffix := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))) + " age1" + strings.Repeat("q", 58)
	g := "box.test 23 " + suffix
	c, _, e := vaultTarget(g, "u123-sub1")
	if e != nil || !strings.Contains(c, "[box.test]:23 ") || !strings.Contains(c, "Port 23\n User u123-sub1\n") {
		t.Fatal(c, e)
	}
	if _, _, e = vaultTarget("", "box.test node "+suffix); e != nil {
		t.Fatal(e)
	}
	for _, u := range []string{"a\nProxyCommand evil", "-x", "root@box", ""} {
		if _, _, e = vaultTarget(g, u); e == nil {
			t.Fatal(u)
		}
	}
}
