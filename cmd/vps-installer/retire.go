package main

import (
	"app/internal/vps"
	_ "embed"
	"errors"
	"golang.org/x/crypto/ssh"
	"os"
	"os/exec"
	"strings"
)

//go:embed retire.sh
var retireScript string

var retirement = []step{{"Systemd", remoteRetire}, {"SSH / WireGuard", revoke}}

func remoteRetire(c *ssh.Client, j vps.Job) error {
	return remote(retireScript)(c, j)
}
func revoke(c *ssh.Client, j vps.Job) error {
	if j.Tunnel != "" {
		peer, e := run(c, j.User, "wg pubkey </opt/retepromo/wg.key", nil)
		if e != nil || !wgKey(peer) {
			return errors.New("tunnel")
		}
		if e = exec.Command("sudo", "-n", "/usr/local/sbin/rp-wg-peer", "remove", j.Tunnel, peer).Run(); e != nil {
			return e
		}
		if _, e = run(c, j.User, "systemctl disable --now wg-quick@rp-node", nil); e != nil {
			return e
		}
	}
	if err := hide(j); err != nil {
		return err
	}
	for _, suffix := range []string{".profile", ".profile.ready", ".ssh", ".hosts", ".key", ".key.pub", ".renew", ".renew.pub"} {
		if e := os.Remove(profile(j) + suffix); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return nil
}
func mayRetire(j vps.Job, r vps.Request) bool {
	return r.Confirm == j.ID && strings.HasPrefix(j.ID, "vps-") && j.ID == alias(r.Fingerprint) && j.User == r.User && r.IP == j.IP && j.Port == r.Port && j.Fingerprint == r.Fingerprint && (j.State == "done" || j.Retiring && j.State == "paused")
}
