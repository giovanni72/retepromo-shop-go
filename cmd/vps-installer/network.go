package main

import (
	"app/internal/vps"
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed edge.sh
var edgeScript string

//go:embed tunnel.sh
var tunnelScript string

func addresses(j vps.Job) (string, string, error) {
	if netip.MustParseAddr(j.IP).IsPrivate() {
		hub, e := netip.ParseAddr(os.Getenv("VPS_PRIVATE_IP"))
		if e == nil && hub.Is4() && hub.IsPrivate() && hub.String() != j.IP {
			return hub.String(), j.IP, nil
		}
	} else if j.Tunnel != "" {
		return "10.50.0.1", j.Tunnel, nil
	}
	return "", "", errors.New("network")
}
func wgKey(s string) bool {
	b, e := base64.StdEncoding.Strict().DecodeString(s)
	return e == nil && len(b) == 32 && base64.StdEncoding.EncodeToString(b) == s
}
func tunnel(c *ssh.Client, j vps.Job) error {
	if j.Tunnel == "" {
		return nil
	}
	endpoint, e := netip.ParseAddrPort(os.Getenv("VPS_WG_ENDPOINT"))
	pub := os.Getenv("VPS_WG_PUBLIC")
	if e != nil || !endpoint.Addr().Is4() || endpoint.Port() == 0 || !wgKey(pub) {
		return errors.New("tunnel configuration")
	}
	script := fmt.Sprintf("endpoint=%s\npublic=%s\naddress=%s\n", endpoint.String(), pub, j.Tunnel) + tunnelScript
	peer, e := run(c, j.User, script, nil)
	if e != nil || !wgKey(peer) {
		return errors.New("wireguard peer")
	}
	return exec.Command("sudo", "-n", "/usr/local/sbin/rp-wg-peer", "add", j.Tunnel, peer).Run()
}
func edge(c *ssh.Client, j vps.Job) error {
	hub, addr, e := addresses(j)
	if e != nil {
		return e
	}
	csr, e := run(c, j.User, asService(`mkdir -p edge
 cd edge
 if [ ! -s node.key ];then openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:prime256v1 -out node.key;fi
 openssl req -new -key node.key -subj /CN=retepromo-node`), nil)
	if e != nil {
		return e
	}
	tlsDir := filepath.Join(home(), "edge/tls")
	var serial [16]byte
	rand.Read(serial[:])
	cmd := exec.Command("openssl", "x509", "-req", "-CA", "ca.pem", "-CAkey", "issuer.key", "-days", "90", "-set_serial", "0x"+fmt.Sprintf("%x", serial), "-subj", "/CN="+j.ID, "-extfile", "node.ext")
	cmd.Dir = tlsDir
	cmd.Stdin = strings.NewReader(csr)
	cert, e := cmd.Output()
	if e != nil {
		return e
	}
	_, e = run(c, j.User, asService(fmt.Sprintf("hub=%s\naddress=%s\nnode=%s\n", hub, addr, j.ID)+edgeScript), bytes.NewReader(cert))
	return e
}
