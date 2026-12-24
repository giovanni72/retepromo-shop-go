package main

import (
	"app/internal/releasefeed"
	"app/internal/vps"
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
	script := servicesScript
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
