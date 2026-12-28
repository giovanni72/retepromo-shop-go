package storagebox

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestAuthorizeSSH(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".ssh"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".ssh", "authorized_keys")
	if err := os.WriteFile(path, []byte("existing\n"), 0600); err != nil {
		t.Fatal(err)
	}
	key := func() ssh.Signer {
		_, priv, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		signer, e := ssh.NewSignerFromKey(priv)
		if e != nil {
			t.Fatal(e)
		}
		return signer
	}
	host := key()
	public := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key().PublicKey())))
	const password = " fixture with spaces "
	var attempts atomic.Int32
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		attempts.Add(1)
		if c.User() != "u1-sub2" || string(p) != password {
			return nil, errors.New("denied")
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan struct{})
	defer func() { l.Close(); <-done }()
	go func() {
		defer close(done)
		for {
			conn, e := l.Accept()
			if e != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			c, chans, requests, e := ssh.NewServerConn(conn, cfg)
			if e != nil {
				conn.Close()
				continue
			}
			go ssh.DiscardRequests(requests)
			for channel := range chans {
				ch, reqs, e := channel.Accept()
				if e != nil {
					continue
				}
				r := <-reqs
				if r == nil {
					ch.Close()
					continue
				}
				var req struct{ Value string }
				ssh.Unmarshal(r.Payload, &req)
				switch {
				case r.Type == "subsystem" && req.Value == "sftp":
					r.Reply(true, nil)
					srv, e := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(dir))
					if e == nil {
						srv.Serve()
						srv.Close()
					}
				case r.Type == "exec" && req.Value == "install-ssh-key":
					r.Reply(true, nil)
					data, _ := io.ReadAll(ch)
					if string(data) == public+"\n" {
						f, e := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
						if e == nil {
							f.Write(data)
							f.Close()
						}
					}
					ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				default:
					r.Reply(false, nil)
				}
				ch.Close()
			}
			c.Close()
		}
	}()
	run := func(pin ssh.PublicKey, pw string) error {
		return installKey(t.Context(), l.Addr().String(), "u1-sub2", public, pin, ssh.Password(pw))
	}
	if run(key().PublicKey(), password) == nil || attempts.Load() != 0 {
		t.Fatal("password sent before host verification")
	}
	if run(host.PublicKey(), "wrong") == nil {
		t.Fatal("wrong password accepted")
	}
	for range 2 {
		if e := run(host.PublicKey(), password); e != nil {
			t.Fatal(e)
		}
	}
	b, e := os.ReadFile(path)
	if e != nil || string(b) != "existing\n"+public+"\n" {
		t.Fatal("unexpected authorized keys")
	}
}
