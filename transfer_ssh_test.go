package main

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// Run the real OpenSSH client and forced command against an isolated
// session server. The test never reads the operator's aliases or credentials.
func transferSSH(t *testing.T, socket string) *atomic.Bool {
	t.Helper()
	var dropCreateReply atomic.Bool
	bin, e := exec.LookPath("ssh")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	hostIP := "127.0.0.1"
	if shared := os.Getenv("ORB_FAULT_DIR"); shared != "" {
		dir = shared
		hostIP = os.Getenv("ORB_FAULT_IP")
		if !net.ParseIP(hostIP).IsPrivate() {
			t.Fatal("IP privato richiesto")
		}
	}
	write := func(name string, data []byte, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if e := os.WriteFile(path, data, mode); e != nil {
			t.Fatal(e)
		}
		return path
	}
	signer := func() (ssh.Signer, ed25519.PrivateKey) {
		_, key, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		s, e := ssh.NewSignerFromKey(key)
		if e != nil {
			t.Fatal(e)
		}
		return s, key
	}
	host, _ := signer()
	client, key := signer()
	block, e := ssh.MarshalPrivateKey(key, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	identity := write("identity", pem.EncodeToMemory(block), 0600)
	listener, e := net.Listen("tcp4", hostIP+":0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { listener.Close() })
	port := listener.Addr().(*net.TCPAddr).Port
	known := write("hosts", []byte(fmt.Sprintf("[%s]:%d %s", hostIP, port, ssh.MarshalAuthorizedKey(host.PublicKey()))), 0600)
	config := write("config", []byte(fmt.Sprintf("Host second\n HostName %s\n Port %d\n IdentitiesOnly yes\n IdentityAgent none\n IdentityFile %q\n UserKnownHostsFile %q\n GlobalKnownHostsFile /dev/null\n", hostIP, port, identity, known)), 0600)
	write("ssh", []byte("#!/bin/sh\nexec \"$TEST_OPENSSH\" -F \"$TEST_CONFIG\" \"$@\"\n"), 0700)
	t.Setenv("TEST_OPENSSH", bin)
	t.Setenv("TEST_CONFIG", config)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if string(k.Marshal()) != string(client.PublicKey().Marshal()) {
			return nil, fmt.Errorf("identità inattesa")
		}
		return &ssh.Permissions{}, nil
	}}
	cfg.AddHostKey(host)
	command := os.Getenv("NETWORK_TEST_AGENT")
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				c, chans, requests, e := ssh.NewServerConn(conn, cfg)
				if e != nil {
					return
				}
				defer c.Close()
				go ssh.DiscardRequests(requests)
				for offer := range chans {
					if offer.ChannelType() != "session" {
						offer.Reject(ssh.Prohibited, "session only")
						continue
					}
					ch, reqs, e := offer.Accept()
					if e != nil {
						return
					}
					for req := range reqs {
						if req.Type != "shell" {
							req.Reply(false, nil)
							continue
						}
						req.Reply(true, nil)
						cmd := exec.Command(command, socket)
						cmd.Stdin, cmd.Stdout = ch, ch
						if os.Getenv("ORB_FAULT_DIR") != "" || dropCreateReply.Load() {
							reader := bufio.NewReader(ch)
							line, err := reader.ReadBytes('\n')
							if err != nil {
								ch.Close()
								return
							}
							if bytes.Contains(line, []byte(`"Action":"plan-create"`)) && dropCreateReply.Swap(false) {
								cmd.Stdout = io.Discard
							}
							if bytes.Contains(line, []byte(`"Action":"stage"`)) && os.Rename(filepath.Join(dir, "disconnect"), filepath.Join(dir, "interrupted")) == nil {
								_, _ = io.CopyN(io.Discard, reader, 4096)
								ch.Close()
								return
							}
							cmd.Stdin = io.MultiReader(bytes.NewReader(line), reader)
						}
						var code uint32
						if cmd.Run() != nil {
							code = 1
						}
						ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{code}))
						ch.Close()
						break
					}
				}
			}()
		}
	}()
	return &dropCreateReply
}
