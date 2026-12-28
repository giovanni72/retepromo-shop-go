package main

import (
	"context"
	"errors"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"app/internal/storagebox"
	"app/internal/vps"
)

func TestInstallerAutomaticStorage(t *testing.T) {
	for _, success := range []bool{false, true} {
		var q queue
		if err := q.load(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		a := storagebox.Account{User: "u123-sub1"}
		j := vps.Job{ID: "test", Storage: &a, State: "running"}
		plan := []step{{"Systemd", func(_ *ssh.Client, j vps.Job) error {
			if j.StorageKey == "" {
				return awaitingKey{storagebox.HetznerHostKey}
			}
			if !success {
				t.Fatal("continued after failed authorization")
			}
			return nil
		}}}
		calls := 0
		q.runPlan(nil, j, plan, "fixture-secret", func(_ context.Context, account storagebox.Account, key, pw string) error {
			calls++
			if account != a || key != storagebox.HetznerHostKey || pw != "fixture-secret" {
				t.Fatal("wrong credentials")
			}
			if !success {
				return errors.New("fixture-secret")
			}
			return nil
		})
		b, err := os.ReadFile(filepath.Join(q.dir, "jobs.json"))
		if err != nil || calls != 1 || strings.Contains(string(b), "fixture-secret") || success != (q.jobs[j.ID].State == "done") || !success && q.jobs[j.ID].State != "paused" {
			t.Fatal("unsafe installer state")
		}
	}
}
func TestInstallerStorageResume(t *testing.T) {
	a := storagebox.Account{Host: "u12-sub1.your-storagebox.de", User: "u12-sub1", Recipient: "age1" + strings.Repeat("a", 58)}
	job := vps.Job{ID: "vps-test", Storage: &a, Done: 4}
	p := &storagebox.Profile{ID: strings.Repeat("1", 24), Account: a, PublicKey: storagebox.HetznerHostKey}
	var steps []string
	approved, active := false, false
	call := func(req storagebox.Action) (storagebox.AccountStatus, error) {
		steps = append(steps, req.Operation)
		if active {
			return storagebox.AccountStatus{Active: p}, nil
		}
		switch req.Operation {
		case "":
			return storagebox.AccountStatus{}, nil
		case "prepare":
			if req.Account != a {
				t.Fatal("different destination")
			}
		case "test":
			if req.ID != p.ID || !approved {
				return storagebox.AccountStatus{}, errors.New("access denied")
			}
		case "activate":
			if !approved || req.ID != p.ID {
				t.Fatal("premature activation")
			}
			active = true
			return storagebox.AccountStatus{Active: p}, nil
		default:
			t.Fatal("unexpected action")
		}
		return storagebox.AccountStatus{Pending: p}, nil
	}
	var wait awaitingKey
	if !errors.As(linkStorage(job, call), &wait) || wait.public != p.PublicKey || !reflect.DeepEqual(steps, []string{"", "prepare"}) {
		t.Fatal(steps)
	}
	job.StorageKey = wait.public
	job.State = "paused"
	var q queue
	dir := t.TempDir()
	if q.load(dir) != nil || q.save(job) != nil || q.load(dir) != nil {
		t.Fatal("journal")
	}
	job = q.list().Jobs[job.ID]
	if job.StorageKey != wait.public || *job.Storage != a || job.Done != 4 {
		t.Fatal(job)
	}
	if linkStorage(job, call) == nil || active {
		t.Fatal("activated despite failed SFTP")
	}
	steps = nil
	approved = true
	if e := linkStorage(job, call); e != nil || !reflect.DeepEqual(steps, []string{"", "prepare", "test", "activate"}) {
		t.Fatal(e, steps)
	}
	steps = nil
	if e := linkStorage(job, call); e != nil || len(steps) != 1 {
		t.Fatal("retry changed active profile", e, steps)
	}
}
func TestInstallerRejectsInvalidAccount(t *testing.T) {
	a := storagebox.Account{Host: "internal", User: "root"}
	if r := handle(vps.Request{Action: "install", Storage: &a}); r.Error != "storage" {
		t.Fatal(r)
	}
}
