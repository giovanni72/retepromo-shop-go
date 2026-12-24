package main

import (
	"app/internal/vps"
	_ "embed"
	"errors"
	"golang.org/x/crypto/ssh"
	"net/url"
	"os"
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
