package storagebox

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var errAuthorization = errors.New("storage box authorization failed")

func ValidPassword(password string) bool {
	return password != "" && len(password) <= 1024 && !strings.ContainsAny(password, "\x00\r\n")
}

// The caller resolves the profile from the node or installer, never from form fields.
func Authorize(ctx context.Context, a Account, public, password string) error {
	if !a.Valid() || !ValidPublicKey(public) || !ValidPassword(password) {
		return errAuthorization
	}
	host, _, _, _, err := ssh.ParseAuthorizedKey([]byte(HetznerHostKey))
	if err != nil {
		return errAuthorization
	}
	return installKey(ctx, net.JoinHostPort(a.Host, "23"), a.User, public, host, ssh.Password(password))
}

func installKey(ctx context.Context, addr, user, public string, host ssh.PublicKey, auth ssh.AuthMethod) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return errAuthorization
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return errAuthorization
	}
	c, ch, req, err := ssh.NewClientConn(conn, addr, &ssh.ClientConfig{
		User:              user,
		Auth:              []ssh.AuthMethod{auth},
		HostKeyCallback:   ssh.FixedHostKey(host),
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
	})
	if err != nil {
		return errAuthorization
	}
	client := ssh.NewClient(c, ch, req)
	defer client.Close()
	found, err := authorized(client, public)
	if err != nil {
		return errAuthorization
	}
	if found {
		return nil
	}
	session, err := client.NewSession()
	if err != nil {
		return errAuthorization
	}
	defer session.Close()
	session.Stdin = strings.NewReader(public + "\n")
	if session.Run("install-ssh-key") != nil {
		return errAuthorization
	}
	if ok, e := authorized(client, public); e != nil || !ok {
		return errAuthorization
	}
	return nil
}

func authorized(client *ssh.Client, public string) (bool, error) {
	fs, e := sftp.NewClient(client)
	if e != nil {
		return false, e
	}
	defer fs.Close()
	f, e := fs.Open(".ssh/authorized_keys")
	if os.IsNotExist(e) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	defer f.Close()
	r := &io.LimitedReader{R: f, N: 1 << 20}
	lines := bufio.NewScanner(r)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == public || strings.HasPrefix(line, public+" ") || strings.HasPrefix(line, public+"\t") {
			return true, nil
		}
	}
	if r.N == 0 {
		return false, errAuthorization
	}
	return false, lines.Err()
}
