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

//go:embed vault-system.sh
var vaultSystemScript string

func configureVault(c *ssh.Client, j vps.Job) error {
	dir := os.Getenv("VPS_VAULTS")
	if dir == "" {
		return provisionAccount(c, j)
	}
	if j.Storage != nil {
		return errors.New("conflicting storage profiles")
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
	target, err := vaultTarget(string(global), string(meta))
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
	setup, err := vaultSetup(os.Getenv("VPS_VAULT_TMP_MIB"), os.Getenv("VPS_VAULT_ALLOW_SWAP"))
	if err != nil {
		return err
	}
	if _, err := run(c, j.User, setup, strings.NewReader(target.pgHosts)); err != nil {
		return errors.New("vault tmpfs o chiavi host pgBackRest")
	}
	conf := target.config + "vault_base=" + base + "\nbackup_node=" + j.ID + "\n"
	sealed, err := run(c, j.User, asService(conf+"{\n"+vaultScript+"\n} >&2\nrecipient="+target.recipient+"\n"+escrowScript), bytes.NewReader(key))
	if err != nil || !strings.HasPrefix(sealed, "-----BEGIN AGE ENCRYPTED FILE-----") {
		return errors.New("vault escrow")
	}
	if err = os.WriteFile(profile(j)+".age.tmp", []byte(sealed+"\n"), 0600); err != nil {
		return err
	}
	return os.Rename(profile(j)+".age.tmp", profile(j)+".age")
}

func vaultSetup(limit, allowSwap string) (string, error) {
	if limit == "" {
		limit = "128"
	}
	size, err := strconv.Atoi(limit)
	if err != nil || size < 64 || size > 1024 {
		return "", errors.New("VPS_VAULT_TMP_MIB deve essere tra 64 e 1024")
	}
	options := "noswap,noexec,nosuid,nodev"
	switch allowSwap {
	case "true":
		options = "noexec,nosuid,nodev"
	case "", "false":
	default:
		return "", errors.New("VPS_VAULT_ALLOW_SWAP non valido")
	}
	return fmt.Sprintf("size=%d\noptions=%s\n", size, options) + vaultSystemScript, nil
}

type vaultProfile struct {
	config, recipient, pgHosts string
}

// The subaccount may have its own DNS name on the same pinned Storage Box.
func vaultTarget(global, node string) (vaultProfile, error) {
	invalid := errors.New("vault target")
	if strings.ContainsAny(strings.TrimSpace(node), "\r\n") || strings.ContainsAny(strings.TrimSpace(global), "\r\n") {
		return vaultProfile{}, invalid
	}
	fields := strings.Fields(node)
	port := 22
	if global != "" {
		g := strings.Fields(global)
		if len(g) != 5 || !validVaultHost(g[0]) {
			return vaultProfile{}, invalid
		}
		var err error
		port, err = strconv.Atoi(g[1])
		if err != nil || port < 1 || port > 65535 {
			return vaultProfile{}, invalid
		}
		if len(fields) == 1 {
			fields = []string{g[0], fields[0]}
		}
		fields = append(fields, g[2:]...)
	}
	if len(fields) != 5 || fields[2] != ssh.KeyAlgoED25519 {
		return vaultProfile{}, invalid
	}
	hostname, username, recipient := fields[0], fields[1], fields[4]
	if !validVaultHost(hostname) || !vaultUser.MatchString(username) || !vaultRecipient.MatchString(recipient) {
		return vaultProfile{}, invalid
	}
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(strings.Join(fields[2:4], " ")))
	if err != nil || host.Type() != ssh.KeyAlgoED25519 {
		return vaultProfile{}, invalid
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
	pgHosts := addr + " " + string(ssh.MarshalAuthorizedKey(host))
	if port == 23 && strings.HasSuffix(strings.ToLower(strings.TrimSuffix(hostname, ".")), ".your-storagebox.de") && ssh.FingerprintSHA256(host) == hetznerEd25519 {
		pgHosts += addr + " " + hetznerECDSA + "\n" + addr + " " + hetznerRSA + "\n"
	}
	return vaultProfile{config: config, recipient: recipient, pgHosts: pgHosts}, nil
}

// Public server keys only. libssh2 can negotiate a different algorithm than OpenSSH.
// https://docs.hetzner.com/storage/storage-box/general/#ssh-host-keys
const (
	hetznerEd25519 = "SHA256:XqONwb1S0zuj5A1CDxpOSuD2hnAArV1A3wKY7Z3sdgM"
	hetznerECDSA   = "ecdsa-sha2-nistp521 AAAAE2VjZHNhLXNoYTItbmlzdHA1MjEAAAAIbmlzdHA1MjEAAACFBAGK0po6usux4Qv2d8zKZN1dDvbWjxKkGsx7XwFdSUCnF19Q8psHEUWR7C/LtSQ5crU/g+tQVRBtSgoUcE8T+FWp5wBxKvWG2X9gD+s9/4zRmDeSJR77W6gSA/+hpOZoSE+4KgNdnbYSNtbZH/dN74EG7GLb/gcIpbUUzPNXpfKl7mQitw=="
	hetznerRSA     = "ssh-rsa AAAAB3NzaC1yc2EAAAABIwAAAQEA5EB5p/5Hp3hGW1oHok+PIOH9Pbn7cnUiGmUEBrCVjnAw+HrKyN8bYVV0dIGllswYXwkG/+bgiBlE6IVIBAq+JwVWu1Sss3KarHY3OvFJUXZoZyRRg/Gc/+LRCE7lyKpwWQ70dbelGRyyJFH36eNv6ySXoUYtGkwlU5IVaHPApOxe4LHPZa/qhSRbPo2hwoh0orCtgejRebNtW5nlx00DNFgsvn8Svz2cIYLxsPVzKgUxs8Zxsxgn+Q/UvR7uq4AbAhyBMLxv7DjJ1pc7PJocuTno2Rw9uMZi1gkjbnmiOh6TTXIEWbnroyIhwc8555uto9melEUmWNQ+C+PwAK+MPw=="
)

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
