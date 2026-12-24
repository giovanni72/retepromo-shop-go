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
	return clearProfile(j)
}
func clearProfile(j vps.Job) error {
	if err := hide(j); err != nil {
		return err
	}
	for _, suffix := range []string{".profile", ".profile.ready", ".ssh", ".hosts", ".key", ".key.pub", ".renew", ".renew.pub", ".peer", ".catalog", ".catalog.pub"} {
		if e := os.Remove(profile(j) + suffix); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	return nil
}
func mayRetire(j vps.Job, r vps.Request) bool {
	return r.Confirm == j.ID && strings.HasPrefix(j.ID, "vps-") && j.ID == alias(r.Fingerprint) && j.User == r.User && r.IP == j.IP && j.Port == r.Port && j.Fingerprint == r.Fingerprint && (j.State == "done" || j.Retiring && j.State == "paused")
}

// A missing machine cannot attest removal. Revoke only our side.
func (q *queue) abandon(r vps.Request) vps.Result {
	q.Lock()
	defer q.Unlock()
	j, ok := q.jobs[r.Confirm]
	if !ok || q.running != "" || j.ID != alias(r.Fingerprint) || j.Fingerprint != r.Fingerprint || j.ID != r.Confirm ||
		!(r.Action == "lost" && j.State == "done" || r.Action == "cancel" && j.State == "paused" && !j.Retiring) {
		return vps.Result{Error: "invalid"}
	}
	if j.Tunnel != "" && j.Done >= 5 {
		b, e := os.ReadFile(profile(j) + ".peer")
		if !(os.IsNotExist(e) && j.Done == 5) {
			if e != nil || !wgKey(string(b)) || exec.Command("sudo", "-n", "/usr/local/sbin/rp-wg-peer", "remove", j.Tunnel, string(b)).Run() != nil {
				return vps.Result{Error: "tunnel"}
			}
		}
	}
	if clearProfile(j) != nil {
		return vps.Result{Error: "journal"}
	}
	j.State = "lost"
	if r.Action == "cancel" {
		j.State = "cancelled"
	}
	j.History = append(j.History, j.State)
	if q.save(j) != nil {
		return vps.Result{Error: "journal"}
	}
	return vps.Result{Info: j.ID}
}
