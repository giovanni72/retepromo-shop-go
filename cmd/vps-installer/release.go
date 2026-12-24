package main

import (
	"app/internal/releasecontrol"
	"app/internal/shopmodules"
	"app/internal/vps"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/ssh"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

//go:embed release.sh
var releaseScript string

//go:embed services.sh
var servicesScript string

func home() string { return os.Getenv("VPS_HOME") }
func asService(script string) string {
	return "runuser -u retepromo -- env HOME=/home/retepromo XDG_RUNTIME_DIR=/run/user/$(id -u retepromo) bash -euo pipefail -c '" + strings.ReplaceAll("umask 077; cd /home/retepromo/.local/share/rp-shop\n"+script, "'", "'\\''") + "'"
}

func modules(root string) ([]shopmodules.Entry, []string, error) {
	entries, e := shopmodules.Load(root)
	if e != nil {
		return nil, nil, e
	}
	selected := []shopmodules.Entry{}
	var files []string
	for _, entry := range entries {
		switch entry.ID {
		case "product-configurator", "central-catalog", "payment-paypal", "stripe":
		default:
			continue
		}
		if _, e := shopmodules.VerifyEntry(root, entry); e != nil {
			return nil, nil, e
		}
		entry.Settings = nil
		entry.Installation = ""
		selected = append(selected, entry)
		files = append(files, filepath.Join("modules", entry.ID, entry.Version+"-"+entry.Digest))
	}
	return selected, files, nil
}
func distribute(c *ssh.Client, j vps.Job) error {
	root := home()
	if !filepath.IsAbs(root) {
		return errors.New("VPS_HOME")
	}
	a, e := run(c, j.User, "dpkg --print-architecture", nil)
	if e != nil || a != runtime.GOARCH {
		return errors.New("architecture")
	}
	control := filepath.Join(root, "control")
	state, e := releasecontrol.Load(control)
	if e != nil || state.Pending != nil {
		return errors.New("release")
	}
	active := state.Active
	if !regexp.MustCompile("^[a-zA-Z0-9._-]+$").MatchString(active.Directory) {
		return errors.New("invalid release directory")
	}
	if fenced, e := releasecontrol.Fenced(control); e != nil || fenced {
		return errors.New("fenced")
	}
	dir, err := os.MkdirTemp("state", "bundle-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	entries, files, e := modules(filepath.Join(root, "modules"))
	if e != nil {
		return e
	}
	raw, e := json.Marshal(entries)
	if e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(dir, "registry.json"), raw, 0600); e != nil {
		return e
	}
	feed := fmt.Sprintf("distribution-%d.json", active.Sequence)
	args := []string{"-cf", filepath.Join(dir, "bundle.tar"), "-C", root, "release.pub.pem", feed, "bin/shop-release", "bin/shop-module", "bin/node-22.24.0", "bin/shop-node", filepath.Join("control/releases", active.Directory)}
	args = append(args, files...)
	abs, e := filepath.Abs(dir)
	if e != nil {
		return e
	}
	args = append(args, "-C", abs, "registry.json")
	if e = exec.Command("tar", args...).Run(); e != nil {
		return e
	}
	bundle, e := os.Open(filepath.Join(dir, "bundle.tar"))
	if e != nil {
		return e
	}
	defer bundle.Close()
	config := fmt.Sprintf("candidate=$PWD/control/releases/%s\nfeed=$PWD/%s\nchannel=%s\nexpected=%s\n", active.Directory, feed, active.Channel, active.FeedSHA256)
	_, e = run(c, j.User, asService(config+releaseScript), bundle)
	return e
}
