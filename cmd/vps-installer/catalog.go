package main

import (
	"app/internal/vps"
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

//go:embed catalog.sh
var catalogScript string

const upstream = "/home/retepromo/.local/share/rp-shop/shops/upstream.sock"

var feeds sync.Map

func catalogEntry(path, hub string) (string, error) {
	key := path + ".catalog"
	if _, e := os.Stat(key); os.IsNotExist(e) {
		if err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).Run(); err != nil {
			return "", err
		}
	}
	pub, e := os.ReadFile(key + ".pub")
	return fmt.Sprintf("from=\"%s\",restrict,port-forwarding,command=\"/bin/false\" %s", hub, pub), e
}
func forwardFeed(j vps.Job) {
	local := os.Getenv("VPS_CATALOG_SOCKET")
	key := profile(j) + ".catalog"
	if !filepath.IsAbs(local) {
		return
	}
	if _, err := os.Stat(key); err != nil {
		return
	}
	_, host, err := addresses(j)
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if _, loaded := feeds.LoadOrStore(j.ID, cancel); loaded {
		cancel()
		return
	}
	go func() {
		for ctx.Err() == nil {
			cmd := exec.CommandContext(ctx, "ssh", "-NT", "-F", "/dev/null", "-oStrictHostKeyChecking=yes", "-oUserKnownHostsFile="+profile(j)+".hosts", "-oGlobalKnownHostsFile=/dev/null", "-oIdentitiesOnly=yes", "-oBatchMode=yes", "-oExitOnForwardFailure=yes", "-oConnectTimeout=6", "-oServerAliveInterval=15", "-oServerAliveCountMax=2", "-i", key, "-p", fmt.Sprint(j.Port), "-R", "127.0.0.1:18448:"+local, "retepromo@"+host)
			_ = cmd.Run()
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
		}
	}()
}
