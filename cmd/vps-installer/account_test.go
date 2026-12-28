package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"app/internal/storagebox"
	"app/internal/vps"
)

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
