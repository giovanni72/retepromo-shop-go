package main

import (
	"bytes"
	"context"
	"crypto/rand"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"app/internal/vps"
)

//go:embed renew.sh
var renewScript string

func sign(ctx context.Context, id, csr string) ([]byte, error) {
	var serial [16]byte
	rand.Read(serial[:])
	cmd := exec.CommandContext(ctx, "openssl", "x509", "-req", "-CA", "ca.pem", "-CAkey", "issuer.key", "-days", "90", "-set_serial", fmt.Sprintf("0x%x", serial), "-subj", "/CN="+id, "-extfile", "node.ext")
	cmd.Dir = filepath.Join(home(), "edge/tls")
	cmd.Stdin = strings.NewReader(csr)
	return cmd.Output()
}

func renew(ctx context.Context, j vps.Job) error {
	_, host, e := addresses(j)
	if e != nil {
		return e
	}
	remote := func(action string, body []byte) (string, error) {
		key := profile(j) + ".renew"
		c := exec.CommandContext(ctx, "ssh", "-F", "/dev/null", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile="+profile(j)+".hosts", "-o", "GlobalKnownHostsFile=/dev/null", "-o", "IdentitiesOnly=yes", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-i", key, "-p", fmt.Sprint(j.Port), "retepromo@"+host, action)
		c.Stdin = bytes.NewReader(body)
		var out commandOutput
		c.Stdout = &out
		if e := c.Run(); e != nil {
			return "", e
		}
		if out.overflow {
			return "", fmt.Errorf("response too large")
		}
		return out.String(), nil
	}
	csr, e := remote("csr", nil)
	if e != nil {
		return e
	}
	cert, e := sign(ctx, j.ID, csr)
	if e != nil {
		return e
	}
	_, e = remote("install", cert)
	return e
}

func due(expiry time.Time) bool { return time.Until(expiry) <= 30*24*time.Hour }
func renewalEntry(path, root, hub string) (string, error) {
	key := path + ".renew"
	if _, e := os.Stat(key); os.IsNotExist(e) {
		if err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).Run(); err != nil {
			return "", err
		}
	}
	pub, e := os.ReadFile(key + ".pub")
	return fmt.Sprintf("from=\"%s\",restrict,command=\"%s/bin/renew\" %s", hub, root, pub), e
}
