package main

import (
	"app/internal/vps"
	"os"
	"testing"
)

func TestLocalRevocation(t *testing.T) {
	for _, state := range []string{"paused", "done"} {
		q := new(queue)
		dir := t.TempDir()
		t.Setenv("VPS_PROFILES", dir)
		t.Setenv("VPS_BRIDGES", "")
		if err := q.load(dir); err != nil {
			t.Fatal(err)
		}
		j := vps.Job{ID: alias("pinned"), Fingerprint: "pinned", State: state}
		q.jobs[j.ID] = j
		if err := os.WriteFile(profile(j)+".key", []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
		r := vps.Request{Action: "lost", Confirm: j.ID}
		if q.abandon(r).Error == "" {
			t.Fatal("missing pin")
		}
		r.Fingerprint = j.Fingerprint
		if state == "paused" {
			if q.abandon(r).Error == "" {
				t.Fatal("wrong state")
			}
			r.Action = "cancel"
		}
		if q.abandon(r).Error != "" || q.abandon(r).Error == "" {
			t.Fatal("revocation")
		}
		if _, err := os.Stat(profile(j) + ".key"); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}
func TestChangedAddressResume(t *testing.T) {
	j := vps.Job{State: "paused", ID: "test", IP: "10.1.1.2", Fingerprint: "host", Done: 6}
	r := vps.Request{Confirm: j.ID, IP: "10.1.1.3", Fingerprint: j.Fingerprint}
	if !canResume(j, r) {
		t.Fatal("pinned host")
	}
	r.IP = "192.0.2.3"
	if canResume(j, r) {
		t.Fatal("changed network class")
	}
	r.IP = "10.1.1.3"
	j.Done = 7
	if canResume(j, r) {
		t.Fatal("gateway")
	}
}
