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
	"strconv"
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
	if err != nil {
		return err
	}
	global, err := os.ReadFile(filepath.Join(dir, "storage-box.conf"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil && len(global) == 0 {
		return errors.New("storage-box.conf vuoto")
	}
	base := "/repo/"
	if len(global) > 0 {
		base = ""
	}
	config, recipient, err := vaultTarget(string(global), string(meta))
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
	conf := "mkdir -p ~/.ssh\ncat >~/.ssh/vault\n" + config + ` IdentityFile ~/.ssh/vault
 BatchMode yes
 IdentitiesOnly yes
 IdentityAgent none
 StrictHostKeyChecking yes
 UserKnownHostsFile ~/.ssh/vault.hosts
 GlobalKnownHostsFile /dev/null
CONFIG
vault_base=` + base + "\nbackup_node=" + j.ID + "\n"
	sealed, err := run(c, j.User, asService(conf+"{\n"+vaultScript+"\n} >&2\nrecipient="+recipient+"\n"+escrowScript), bytes.NewReader(key))
	if err != nil || !strings.HasPrefix(sealed, "-----BEGIN AGE ENCRYPTED FILE-----") {
		return errors.New("vault escrow")
	}
	if err = os.WriteFile(profile(j)+".age.tmp", []byte(sealed+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(profile(j)+".age.tmp", profile(j)+".age")
}

// A global profile pins the endpoint once. Only the sub-account varies by node.
func vaultTarget(global, node string) (string, string, error) {
	invalid := errors.New("vault target")
	fields := strings.Fields(node)
	port := 22
	if global != "" {
		g := strings.Fields(global)
		if len(g) != 5 || len(fields) != 1 {
			return "", "", invalid
		}
		var err error
		port, err = strconv.Atoi(g[1])
		if err != nil || port < 1 || port > 65535 {
			return "", "", invalid
		}
		fields = []string{g[0], fields[0], g[2], g[3], g[4]}
	}
	if len(fields) != 5 || !regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]*$`).MatchString(fields[0]) || !regexp.MustCompile(`^[a-z][a-z0-9_-]*$`).MatchString(fields[1]) || fields[2] != "ssh-ed25519" || !regexp.MustCompile(`^age1[a-z0-9]{58}$`).MatchString(fields[4]) {
		return "", "", invalid
	}
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(fields[2:4], " ")))
	if err != nil {
		return "", "", invalid
	}
	addr := fields[0]
	if port != 22 {
		addr = "[" + addr + "]:" + strconv.Itoa(port)
	}
	return "echo '" + addr + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(host))) + "' >~/.ssh/vault.hosts\ncat >~/.ssh/config <<'CONFIG'\nHost rp-vault\n HostName " + fields[0] + "\n Port " + strconv.Itoa(port) + "\n User " + fields[1] + "\n", fields[4], nil
}
