package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"app/internal/shops"
	"app/internal/vps"
	"golang.org/x/crypto/ssh"
)

func profile(j vps.Job) string { return filepath.Join(os.Getenv("VPS_PROFILES"), j.ID) }
func register(c *ssh.Client, j vps.Job) error {
	hub, addr, e := addresses(j)
	if e != nil {
		return e
	}
	dir := os.Getenv("VPS_PROFILES")
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, " \n\t%") {
		return errors.New("profile path")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := profile(j)
	key := path + ".key"
	if _, e = os.Stat(key); os.IsNotExist(e) {
		if e = exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).Run(); e != nil {
			return e
		}
	}
	pub, e := os.ReadFile(key + ".pub")
	if e != nil {
		return e
	}
	host, e := run(c, j.User, "cat /etc/ssh/ssh_host_ed25519_key.pub", nil)
	if e != nil {
		return e
	}
	k, _, _, _, e := ssh.ParseAuthorizedKey([]byte(host))
	if e != nil || ssh.FingerprintSHA256(k) != j.Fingerprint {
		return errors.New("SSH key mismatch")
	}
	root := "/home/retepromo/.local/share/rp-shop"
	entry := fmt.Sprintf("from=\"%s\",restrict,command=\"%s/bin/shop-node %s/shops/control.sock\" %s", hub, root, root, pub)
	extra, e := renewalEntry(path, root, hub)
	if e != nil {
		return e
	}
	entry += extra
	if os.Getenv("VPS_CATALOG_SOCKET") != "" {
		feed, err := catalogEntry(path, hub)
		if err != nil {
			return err
		}
		entry += feed
	}
	_, e = run(c, j.User, asService("cat >bin/renew;chmod 700 bin/renew"), strings.NewReader(renewScript))
	if e != nil {
		return e
	}
	_, e = run(c, j.User, asService(`mkdir -p "$HOME/.ssh";chmod 700 "$HOME/.ssh";cat >"$HOME/.ssh/authorized_keys"`), strings.NewReader(entry))
	if e != nil {
		return e
	}
	known := addr
	if j.Port != 22 {
		known = fmt.Sprintf("[%s]:%d", addr, j.Port)
	}
	if e = os.WriteFile(path+".hosts", []byte(known+" "+host+"\n"), 0600); e != nil {
		return e
	}
	cfg := fmt.Sprintf("Host %s\n HostName %s\n Port %d\n User retepromo\n IdentityFile %s\n IdentityAgent none\n IdentitiesOnly yes\n UserKnownHostsFile %s.hosts\n GlobalKnownHostsFile /dev/null\n", j.ID, addr, j.Port, key, path)
	if e = os.WriteFile(path+".ssh", []byte(cfg), 0600); e != nil {
		return e
	}
	return publish(j, addr+":18444")
}
func publish(j vps.Job, addr string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	g := shops.Gateway{Addresses: map[string]string{j.ID: addr}}
	if e := g.Check(ctx, os.Getenv("VPS_TLS_NAME"), j.ID); e != nil {
		return e
	}
	p := shops.Remote{Alias: j.ID, Config: profile(j) + ".ssh"}
	r, e := p.Call(ctx, shops.Command{Action: "status"}, nil, nil)
	if e != nil || r.Stores == nil || len(r.Stores) != 0 {
		return errors.New("status")
	}
	path := bridgePath(j) + ".profile"
	if e = expose(j, addr); e != nil {
		return e
	}
	for {
		if b, e := os.ReadFile(path + ".ready"); e == nil && string(b) == j.ID {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
