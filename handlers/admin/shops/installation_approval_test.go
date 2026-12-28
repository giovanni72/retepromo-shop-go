package shops

import (
	"app/internal/shops"
	"app/internal/storagebox"
	"app/internal/vps"
	"testing"
	"time"
)

func TestInstallationScope(t *testing.T) {
	s := scopeFor(1, "session", vps.Request{Action: "install", IP: "192.0.2.1", Port: 22, User: "root", Fingerprint: "test"})
	token := issueApproval(s)
	if !consumeApproval(token, s) || consumeApproval(token, s) {
		t.Fatal("grant must work once")
	}
	for _, change := range []func(*installationScope){
		func(v *installationScope) { v.actor++ }, func(v *installationScope) { v.session += "x" }, func(v *installationScope) { v.user += "x" }, func(v *installationScope) { v.ip += "1" }, func(v *installationScope) { v.fingerprint += "x" }, func(v *installationScope) { v.port++ }, func(v *installationScope) { v.action = "retire" },
	} {
		other := s
		change(&other)
		token = issueApproval(s)
		if consumeApproval(token, other) || consumeApproval(token, s) {
			t.Fatal("reused grant", other)
		}
	}
	installationGrants.Store("expired", installationGrant{s, time.Now().Add(-time.Minute)})
	if consumeApproval("expired", s) {
		t.Fatal("expired grant")
	}
}
func TestStorageReservations(t *testing.T) {
	a := storagebox.Account{User: "u1-sub1"}
	jobs := map[string]vps.Job{"x": {ID: "x", State: "paused", Storage: &a}}
	node := shops.Node{ID: "local"}
	node.Resources.Account = &storagebox.AccountStatus{Pending: &storagebox.Profile{Account: a}}
	if !usedStorageUser(a.User, "local", nil, jobs) || usedStorageUser(a.User, "x", nil, jobs) || !usedStorageUser(a.User, "x", []shops.Node{node}, nil) {
		t.Fatal("duplicate account protection")
	}
}
