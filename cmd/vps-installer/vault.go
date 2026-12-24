package main

import (
	"app/internal/vps"
	"bytes"
	_ "embed"
	"errors"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed escrow.sh
var escrowScript string

//go:embed vault.sh
var vaultScript string

func configureVault(c *ssh.Client, j vps.Job) error {
	dir := os.Getenv("VPS_VAULTS")
	if dir == "" {
		return nil
	}
	path := filepath.Join(dir, j.ID)
	meta, err := os.ReadFile(path + ".target")
	fields := strings.Fields(string(meta))
	if err != nil || len(fields) != 5 || !regexp.MustCompile(`^[a-zA-Z0-9.-]+$`).MatchString(fields[0]) || !regexp.MustCompile(`^[a-z][a-z0-9_-]*$`).MatchString(fields[1]) || fields[2] != "ssh-ed25519" || !regexp.MustCompile(`^age1[a-z0-9]{58}$`).MatchString(fields[4]) {
		return errors.New("vault target")
	}
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(fields[2:4], " ")))
	if err != nil {
		return err
	}
	key, err := os.ReadFile(path + ".key")
	if err != nil {
		return err
	}
	if _, err = ssh.ParsePrivateKey(key); err != nil {
		return err
	}
	conf := "mkdir -p ~/.ssh\ncat >~/.ssh/vault\necho '" + fields[0] + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(host))) + "' >~/.ssh/vault.hosts\ncat >~/.ssh/config <<'CONFIG'\nHost rp-vault\n HostName " + fields[0] + "\n User " + fields[1] + `
 IdentityFile ~/.ssh/vault
 BatchMode yes
 IdentitiesOnly yes
 IdentityAgent none
 StrictHostKeyChecking yes
 UserKnownHostsFile ~/.ssh/vault.hosts
 GlobalKnownHostsFile /dev/null
CONFIG
backup_node=` + j.ID + "\n"
	sealed, err := run(c, j.User, asService(conf+"{\n"+vaultScript+"\n} >&2\nrecipient="+fields[4]+"\n"+escrowScript), bytes.NewReader(key))
	if err != nil || !strings.HasPrefix(sealed, "-----BEGIN AGE ENCRYPTED FILE-----") {
		return errors.New("vault escrow")
	}
	if err = os.WriteFile(profile(j)+".age.tmp", []byte(sealed+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(profile(j)+".age.tmp", profile(j)+".age")
}
