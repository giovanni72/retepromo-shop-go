package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"app/internal/vps"
	"golang.org/x/crypto/ssh"
)

func TestSSHChecksIdentityBeforeCredentials(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.MarshalPrivateKey(priv, "temporary")
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			attempts.Add(1)
			if string(p) != "temporary" {
				return nil, errors.New("denied")
			}
			return nil, nil
		},
		PublicKeyCallback: func(_ ssh.ConnMetadata, p ssh.PublicKey) (*ssh.Permissions, error) {
			attempts.Add(1)
			if ssh.FingerprintSHA256(p) != ssh.FingerprintSHA256(signer.PublicKey()) {
				return nil, errors.New("denied")
			}
			return nil, nil
		},
	}
	cfg.AddHostKey(signer)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			raw, e := l.Accept()
			if e != nil {
				return
			}
			raw.SetDeadline(time.Now().Add(5 * time.Second))
			c, _, _, e := ssh.NewServerConn(raw, cfg)
			if e == nil {
				c.Wait()
			}
			raw.Close()
		}
	}()
	r := vps.Request{IP: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "ubuntu", Action: "identify", Secret: "temporary"}
	_, pin, e := connect(r)
	if e == nil || pin != ssh.FingerprintSHA256(signer.PublicKey()) {
		t.Fatal("identify")
	}
	r.Action = "inspect"
	r.Fingerprint = "wrong"
	if _, _, e = connect(r); e == nil || attempts.Load() != 0 {
		t.Fatal("credentials sent before fingerprint check")
	}
	r.Fingerprint = pin
	t.Setenv("VPS_BOOTSTRAP_KEY", "")
	r.Secret = "@profile"
	if _, _, e = connect(r); e == nil || attempts.Load() != 0 {
		t.Fatal("missing profile used as password")
	}
	for _, secret := range []string{"temporary", string(pem.EncodeToMemory(key))} {
		r.Secret = secret
		c, _, err := connect(r)
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
	}
}

func TestBoundedSSHOutput(t *testing.T) {
	var out commandOutput
	out.Write(make([]byte, 1<<20))
	if out.overflow {
		t.Fatal("premature limit")
	}
	n, e := out.Write([]byte("more"))
	if e != nil || n != 4 || !out.overflow || out.Len() != 1<<20 {
		t.Fatal("unbounded output")
	}
}
