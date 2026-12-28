package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"app/internal/shops"
	"app/internal/vps"
)

func monitor(ctx context.Context) {
	sent := map[string]string{}
	client := &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for {
		for _, j := range jobs.list().Jobs {
			if j.State != "done" {
				continue
			}
			status := probe(ctx, j)
			jobs.Lock()
			jobs.health[j.ID] = status
			jobs.Unlock()
			state := alert(status)
			signature := state + "|" + strings.Join(status.BackupIssues, ",")
			if sent[j.ID] != signature && (sent[j.ID] == "" && state == "ok" || notify(ctx, j.ID, state, client, status.BackupIssues...)) {
				sent[j.ID] = signature
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

func probe(parent context.Context, j vps.Job) vps.Health {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	h := vps.Health{Checked: time.Now().UTC()}
	if info, err := os.Stat(profile(j) + ".age"); err == nil && info.Size() > 0 {
		confirmed := info.ModTime().UTC()
		h.Escrow = &confirmed
	}
	if domain := os.Getenv("VPS_PUBLIC_TLS_" + strings.ReplaceAll(j.IP, ".", "_")); domain != "" {
		h.Domain = domain
		h.Expires = certificate(ctx, j.IP, domain)
	}
	_, host, e := addresses(j)
	if e != nil {
		return h
	}
	g := shops.Gateway{Addresses: map[string]string{j.ID: host + ":18444"}}
	h.Internal, _ = g.Certificate(ctx, os.Getenv("VPS_TLS_NAME"), j.ID)
	if h.Internal != nil && due(*h.Internal) && renew(ctx, j) == nil {
		time.Sleep(300 * time.Millisecond)
		h.Internal, _ = g.Certificate(ctx, os.Getenv("VPS_TLS_NAME"), j.ID)
	}
	h.Reachable = h.Internal != nil
	if h.Reachable {
		remote := shops.Remote{Alias: j.ID, Config: profile(j) + ".ssh"}
		if reply, e := remote.Call(ctx, shops.Command{Action: "status"}, nil, nil); e == nil {
			if a := reply.Resources.Account; a != nil && a.Active != nil && a.Active.Receipt != "" {
				h.Escrow = a.Active.Activated
			}
			applyBackupHealth(&h, reply)
		} else {
			h.Reachable = false
		}
	}
	return h
}

func certificate(ctx context.Context, ip, domain string) *time.Time {
	config := &tls.Config{ServerName: domain, MinVersion: tls.VersionTLS12}
	if file := os.Getenv("VPS_PUBLIC_CA"); file != "" {
		b, e := os.ReadFile(file)
		config.RootCAs = x509.NewCertPool()
		if e != nil || !config.RootCAs.AppendCertsFromPEM(b) {
			return nil
		}
	}
	d := tls.Dialer{Config: config, NetDialer: &net.Dialer{Timeout: 4 * time.Second}}
	c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, "443"))
	if e != nil {
		return nil
	}
	defer c.Close()
	expiry := c.(*tls.Conn).ConnectionState().PeerCertificates[0].NotAfter.UTC()
	return &expiry
}

func applyBackupHealth(h *vps.Health, reply shops.Reply) {
	add := func(code string) { h.BackupIssues = append(h.BackupIssues, code) }
	if a := reply.Resources.Account; a != nil && (a.Error != "" || a.Active != nil && reply.Resources.Box == nil) {
		add("profile")
	}
	if wal := reply.Resources.WAL; wal != nil && wal.Error {
		add("wal")
	}
	if box := reply.Resources.Box; box != nil {
		h.PolicyChecked = box.PolicyChecked
		if box.State != "online" {
			add("repository")
		}
		if box.Total > 0 && box.Free < box.Total/10 {
			add("space")
		}
		if box.Integrity != nil && box.Integrity.Status == "error" {
			add("integrity")
		}
		for _, item := range box.Late {
			_, kind, _ := strings.Cut(item, " / ")
			switch kind {
			case "registry", "database", "media", "full", "node", "rotation":
				add("late-" + kind)
			default:
				add("late-policy")
			}
		}
	}
	for _, b := range reply.Backups {
		if b.Domain == "@registry" && b.Kind == "registry" {
			h.Registry = b.Verified
		}
		if b.Domain == "@repository" || b.Finished != nil && (b.Verified == nil || b.Verified.Before(b.Started)) {
			add("failed")
		}
	}
	slices.Sort(h.BackupIssues)
	h.BackupIssues = slices.Compact(h.BackupIssues)
	h.RepositoryError = len(h.BackupIssues) > 0
}
