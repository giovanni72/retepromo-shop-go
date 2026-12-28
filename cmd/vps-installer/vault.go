package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"app/internal/vps"
	"golang.org/x/crypto/ssh"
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
	conf := config + "vault_base=" + base + "\nbackup_node=" + j.ID + "\n"
	sealed, err := run(c, j.User, asService(conf+"{\n"+vaultScript+"\n} >&2\nrecipient="+recipient+"\n"+escrowScript), bytes.NewReader(key))
	if err != nil || !strings.HasPrefix(sealed, "-----BEGIN AGE ENCRYPTED FILE-----") {
		return errors.New("vault escrow")
	}
	if err = os.WriteFile(profile(j)+".age.tmp", []byte(sealed+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(profile(j)+".age.tmp", profile(j)+".age")
}

// The subaccount may have its own DNS name on the same pinned Storage Box.
func vaultTarget(global, node string) (string, string, error) {
	invalid := errors.New("vault target")
	if strings.ContainsAny(strings.TrimSpace(node), "\r\n") || strings.ContainsAny(strings.TrimSpace(global), "\r\n") {
		return "", "", invalid
	}
	fields := strings.Fields(node)
	port := 22
	if global != "" {
		g := strings.Fields(global)
		if len(g) != 5 || !validVaultHost(g[0]) {
			return "", "", invalid
		}
		var err error
		port, err = strconv.Atoi(g[1])
		if err != nil || port < 1 || port > 65535 {
			return "", "", invalid
		}
		if len(fields) == 1 {
			fields = []string{g[0], fields[0]}
		}
		fields = append(fields, g[2:]...)
	}
	if len(fields) != 5 || fields[2] != ssh.KeyAlgoED25519 {
		return "", "", invalid
	}
	hostname, username, recipient := fields[0], fields[1], fields[4]
	if !validVaultHost(hostname) || !vaultUser.MatchString(username) || !vaultRecipient.MatchString(recipient) {
		return "", "", invalid
	}
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(fields[2:4], " ")))
	if err != nil || host.Type() != ssh.KeyAlgoED25519 {
		return "", "", invalid
	}
	addr := hostname
	if port != 22 {
		addr = fmt.Sprintf("[%s]:%d", hostname, port)
	}
	config := fmt.Sprintf(`mkdir -p ~/.ssh
cat >~/.ssh/vault
echo '%s %s' >~/.ssh/vault.hosts
cat >~/.ssh/config <<'CONFIG'
Host rp-vault
 HostName %s
 Port %d
 User %s
 IdentityFile ~/.ssh/vault
 BatchMode yes
 IdentitiesOnly yes
 IdentityAgent none
 StrictHostKeyChecking yes
 UserKnownHostsFile ~/.ssh/vault.hosts
 GlobalKnownHostsFile /dev/null
CONFIG
`, addr, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(host))), hostname, port, username)
	return config, recipient, nil
}

var (
	vaultHostLabel = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	vaultUser      = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	vaultRecipient = regexp.MustCompile(`^age1[a-z0-9]{58}$`)
)

func validVaultHost(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if !vaultHostLabel.MatchString(label) {
			return false
		}
	}
	return true
}
