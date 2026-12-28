package main

import (
	"app/internal/releasefeed"
	"app/internal/vps"
	"app/scripts"
	_ "embed"
	"errors"
	"golang.org/x/crypto/ssh"
	"net/url"
	"os"
	"regexp"
	"strings"
)

//go:embed system.sh
var systemScript string

//go:embed database.sh
var databaseScript string

func remote(script string) func(*ssh.Client, vps.Job) error {
	return func(c *ssh.Client, j vps.Job) error {
		_, e := run(c, j.User, "node="+j.ID+"\n"+script, nil)
		return e
	}
}
func database(c *ssh.Client, j vps.Job) error {
	origin := os.Getenv("VPS_ORIGIN")
	u, e := url.Parse(origin)
	env := "production"
	if origin == "http://localhost:8000" {
		env = "local"
	} else if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || origin != "https://"+u.Host || strings.ContainsAny(origin, "'\n\r") {
		return errors.New("invalid origin")
	}
	return remote("origin='"+origin+"'\nenvironment="+env+"\n"+databaseScript)(c, j)
}

//go:embed supervisor.sh
var supervisorScript string

func services(c *ssh.Client, j vps.Job) error {
	if err := configureVault(c, j); err != nil {
		return err
	}
	script := servicesScript + "\n" + monitorSetup(j.ID)
	if os.Getenv("VPS_CATALOG_SOCKET") != "" {
		if _, err := run(c, j.User, catalogScript, nil); err != nil {
			return err
		}
		script = "sed -i '/^SHOPS_CATALOG_UPSTREAM=/d' shops.env\necho SHOPS_CATALOG_UPSTREAM=" + upstream + " >>shops.env\n" + script
	}
	if feed := os.Getenv("VPS_RELEASE_FEED"); feed != "" {
		if _, err := releasefeed.FeedURL(feed); err != nil || !regexp.MustCompile(`^https://[a-zA-Z0-9._:/-]+$`).MatchString(feed) {
			return errors.New("invalid distribution URL")
		}
		script = "feedurl=" + feed + "\n" + supervisorScript + "\n" + script
	}
	return remote(asService(script))(c, j)
}

// Install the same monitor used by the standalone lab without transferring
// the central webhook credentials to tenant nodes.
func monitorSetup(node string) string {
	return `mkdir -p bin "$HOME/.config/systemd/user"
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
cat >"$stage/monitor.py" <<'RP_MONITOR'
` + scripts.Monitor + `
RP_MONITOR
cat >"$stage/rp-monitor.service" <<'RP_SERVICE'
` + scripts.MonitorService + `
RP_SERVICE
cat >"$stage/rp-monitor.timer" <<'RP_TIMER'
` + scripts.MonitorTimer + `
RP_TIMER
install -m 700 "$stage/monitor.py" bin/monitor_fleet.py
install -m 600 "$stage"/rp-monitor.* "$HOME/.config/systemd/user/"
if ! test -e monitor.json;then
  printf '%s\n' '{"node":"` + node + `","vault":"auto","http":{}}' >monitor.json
fi
systemctl --user daemon-reload
systemctl --user enable rp-monitor.timer
systemctl --user restart rp-monitor.timer
systemctl --user is-active --quiet rp-monitor.timer
`
}
