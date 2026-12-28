package shops

import (
	"app/internal/storagebox"
	"app/internal/vps"
	"strings"
	"testing"
)

func TestStorageAuthorizationConsistency(t *testing.T) {
	if !lockStorage("local") {
		t.Fatal("lock")
	}
	defer storageOperations.Delete("local")
	if lockStorage("local") {
		t.Fatal("concurrent change accepted")
	}
	in := authorizationRequest{User: "u1-sub2", PublicKey: storagebox.HetznerHostKey}
	p := &storagebox.Profile{PublicKey: in.PublicKey, Account: storagebox.Account{User: in.User, Host: in.User + ".your-storagebox.de", Recipient: "age1" + strings.Repeat("a", 58)}}
	if !in.matches(p) || in.matches(nil) {
		t.Fatal("profile")
	}
	in.PublicKey = "stale"
	if in.matches(p) {
		t.Fatal("changed key")
	}
	in.PublicKey = p.PublicKey
	in.User = "u1-sub3"
	if in.matches(p) {
		t.Fatal("changed account")
	}
}
func TestStorageInstallerAuthorization(t *testing.T) {
	j := vps.Job{State: "paused", Done: 4, Storage: &storagebox.Account{User: "u1-sub2"}, StorageKey: storagebox.HetznerHostKey}
	p := installerProfile(j)
	if p == nil || p.PublicKey != j.StorageKey || p.User != j.Storage.User {
		t.Fatal("missing installer profile")
	}
	for _, change := range []func(*vps.Job){
		func(j *vps.Job) { j.Retiring = true }, func(j *vps.Job) { j.Done++ }, func(j *vps.Job) { j.State = "running" }, func(j *vps.Job) { j.Storage = nil }, func(j *vps.Job) { j.StorageKey += "\nextra" },
	} {
		copy := j
		change(&copy)
		if installerProfile(copy) != nil {
			t.Fatal("unexpected installer authorization")
		}
	}
}
